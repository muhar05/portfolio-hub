package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/muhar05/portfolio-hub/internal/domain"
	"github.com/muhar05/portfolio-hub/internal/notifier"
	redisrepo "github.com/muhar05/portfolio-hub/internal/repository/redis"
)

// LinkRepository defines the persistence contract required by LinkService.
type LinkRepository interface {
	Create(ctx context.Context, in domain.CreateLinkInput) (*domain.Link, error)
	GetActiveBySlug(ctx context.Context, slug string) (*domain.Link, error)
	List(ctx context.Context) ([]domain.Link, error)
	Update(ctx context.Context, slug string, in domain.UpdateLinkInput) (*domain.Link, error)
	Delete(ctx context.Context, slug string) error
	RecordClick(ctx context.Context, click domain.LinkClick) error
	GetAnalytics(ctx context.Context, days int) (*domain.AnalyticsSummary, error)
}

// LinkCache defines the caching contract required by LinkService.
type LinkCache interface {
	Get(ctx context.Context, slug string) (*domain.CachedLink, error)
	Set(ctx context.Context, link domain.CachedLink) error
	SetNotFound(ctx context.Context, slug string) error
	Invalidate(ctx context.Context, slug string) error
}

// LinkService coordinates link management, fast redirects, and async click tracking.
type LinkService struct {
	repo       LinkRepository
	cache      LinkCache
	workerPool *notifier.WorkerPool
	notifier   notifier.Notifier
	ipSalt     string
	logger     *slog.Logger
}

// NewLinkService creates a LinkService with all dependencies injected.
func NewLinkService(
	repo LinkRepository,
	cache LinkCache,
	workerPool *notifier.WorkerPool,
	alertNotifier notifier.Notifier,
	ipSalt string,
	logger *slog.Logger,
) *LinkService {
	return &LinkService{
		repo:       repo,
		cache:      cache,
		workerPool: workerPool,
		notifier:   alertNotifier,
		ipSalt:     ipSalt,
		logger:     logger,
	}
}

func (s *LinkService) CreateLink(ctx context.Context, in domain.CreateLinkInput) (*domain.Link, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.TargetURL = strings.TrimSpace(in.TargetURL)
	in.Label = strings.TrimSpace(in.Label)
	in.Notes = strings.TrimSpace(in.Notes)

	if !domain.IsValidSlug(in.Slug) {
		return nil, fmt.Errorf("%w: slug must be lowercase alphanumeric/dash/underscore and not reserved", domain.ErrInvalidInput)
	}
	if !isValidHTTPURL(in.TargetURL) {
		return nil, fmt.Errorf("%w: target_url must be a valid http or https URL", domain.ErrInvalidInput)
	}

	link, err := s.repo.Create(ctx, in)
	if err != nil {
		return nil, err
	}

	// Clear any negative cache entry if someone probed this slug before creation.
	_ = s.cache.Invalidate(ctx, link.Slug)
	return link, nil
}

func (s *LinkService) ListLinks(ctx context.Context) ([]domain.Link, error) {
	return s.repo.List(ctx)
}

func (s *LinkService) UpdateLink(ctx context.Context, slug string, in domain.UpdateLinkInput) (*domain.Link, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if in.TargetURL != nil {
		trimmed := strings.TrimSpace(*in.TargetURL)
		if !isValidHTTPURL(trimmed) {
			return nil, fmt.Errorf("%w: target_url must be a valid http or https URL", domain.ErrInvalidInput)
		}
		in.TargetURL = &trimmed
	}

	link, err := s.repo.Update(ctx, slug, in)
	if err != nil {
		return nil, err
	}

	_ = s.cache.Invalidate(ctx, slug)
	return link, nil
}

func (s *LinkService) DeleteLink(ctx context.Context, slug string) error {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if err := s.repo.Delete(ctx, slug); err != nil {
		return err
	}
	_ = s.cache.Invalidate(ctx, slug)
	return nil
}

// ResolveAndTrack resolves a slug via Redis (fallback Postgres), enqueues async tracking, and returns the target URL.
func (s *LinkService) ResolveAndTrack(ctx context.Context, slug, clientIP, userAgent, referer string) (string, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if !domain.IsValidSlug(slug) {
		return "", domain.ErrLinkNotFound
	}

	resolved, err := s.resolveLink(ctx, slug)
	if err != nil {
		return "", err
	}

	deviceType := domain.DetectDeviceType(userAgent)
	click := domain.LinkClick{
		LinkID:     resolved.ID,
		Slug:       resolved.Slug,
		IPHash:     domain.HashIP(clientIP, s.ipSalt),
		UserAgent:  truncate(userAgent, 512),
		DeviceType: deviceType,
		Referer:    truncate(referer, 512),
	}

	// Non-blocking enqueue so the 302 redirect returns immediately.
	s.workerPool.Submit(func(jobCtx context.Context) {
		if err := s.repo.RecordClick(jobCtx, click); err != nil {
			s.logger.Error("failed to record click",
				slog.String("slug", click.Slug),
				slog.String("error", err.Error()),
			)
		}

		// Skip noisy link-preview crawlers on Telegram while still recording them in Postgres.
		if deviceType == "bot" {
			return
		}

		label := resolved.Label
		if label == "" {
			label = resolved.Slug
		}
		ref := click.Referer
		if ref == "" {
			ref = "direct"
		}

		msg := fmt.Sprintf(
			"<b>Link Clicked!</b>\nSlug: <code>/%s</code>\nLabel: %s\nDevice: %s\nReferer: %s",
			notifier.EscapeHTML(resolved.Slug),
			notifier.EscapeHTML(label),
			notifier.EscapeHTML(deviceType),
			notifier.EscapeHTML(ref),
		)
		if err := s.notifier.Send(jobCtx, msg); err != nil {
			s.logger.Warn("failed to send telegram click alert", slog.String("error", err.Error()))
		}
	})

	return resolved.TargetURL, nil
}

func (s *LinkService) resolveLink(ctx context.Context, slug string) (*domain.CachedLink, error) {
	// 1. Fast path: Redis cache
	cached, err := s.cache.Get(ctx, slug)
	if err == nil {
		return cached, nil
	}
	if errors.Is(err, domain.ErrLinkNotFound) {
		return nil, domain.ErrLinkNotFound
	}
	if !errors.Is(err, redisrepo.ErrCacheMiss) {
		// Redis unreachable? Degrade gracefully to Postgres instead of failing the redirect.
		s.logger.Warn("redis cache read failed, falling back to postgres", slog.String("error", err.Error()))
	}

	// 2. Fallback: PostgreSQL
	link, err := s.repo.GetActiveBySlug(ctx, slug)
	if errors.Is(err, domain.ErrLinkNotFound) {
		_ = s.cache.SetNotFound(ctx, slug)
		return nil, domain.ErrLinkNotFound
	}
	if err != nil {
		return nil, err
	}

	resolved := &domain.CachedLink{
		ID:        link.ID,
		Slug:      link.Slug,
		TargetURL: link.TargetURL,
		Label:     link.Label,
	}
	_ = s.cache.Set(ctx, *resolved)
	return resolved, nil
}

func (s *LinkService) GetAnalytics(ctx context.Context, days int) (*domain.AnalyticsSummary, error) {
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	return s.repo.GetAnalytics(ctx, days)
}

func isValidHTTPURL(raw string) bool {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
