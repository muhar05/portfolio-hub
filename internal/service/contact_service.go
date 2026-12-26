package service

import (
	"context"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/muhar05/portfolio-hub/internal/domain"
	"github.com/muhar05/portfolio-hub/internal/notifier"
	redisrepo "github.com/muhar05/portfolio-hub/internal/repository/redis"
)

const (
	contactRateLimitMax    = 3
	contactRateLimitWindow = 15 * time.Minute
)

// ContactRepository defines the persistence contract for contact messages.
type ContactRepository interface {
	Create(ctx context.Context, msg domain.ContactMessage) (*domain.ContactMessage, error)
	List(ctx context.Context, limit int) ([]domain.ContactMessage, error)
}

// RateLimiter defines the Redis rate-limiting contract.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (redisrepo.RateLimitResult, error)
}

// ContactService validates, rate-limits, persists, and alerts on portfolio contact submissions.
type ContactService struct {
	repo       ContactRepository
	limiter    RateLimiter
	workerPool *notifier.WorkerPool
	notifier   notifier.Notifier
	ipSalt     string
	logger     *slog.Logger
}

func NewContactService(
	repo ContactRepository,
	limiter RateLimiter,
	workerPool *notifier.WorkerPool,
	alertNotifier notifier.Notifier,
	ipSalt string,
	logger *slog.Logger,
) *ContactService {
	return &ContactService{
		repo:       repo,
		limiter:    limiter,
		workerPool: workerPool,
		notifier:   alertNotifier,
		ipSalt:     ipSalt,
		logger:     logger,
	}
}

// Submit handles a new contact form submission and returns RetryAfter if rate-limited.
func (s *ContactService) Submit(ctx context.Context, in domain.CreateContactInput, clientIP, userAgent string) (*domain.ContactMessage, time.Duration, error) {
	// Honeypot trap: bots that fill the hidden "website" field get silently ignored.
	if strings.TrimSpace(in.Website) != "" {
		s.logger.Info("honeypot triggered on contact form, ignoring spam")
		return nil, 0, nil
	}

	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.TrimSpace(in.Email)
	in.Subject = strings.TrimSpace(in.Subject)
	in.Message = strings.TrimSpace(in.Message)

	if len(in.Name) < 2 || len(in.Name) > 120 {
		return nil, 0, fmt.Errorf("%w: name must be between 2 and 120 characters", domain.ErrInvalidInput)
	}
	if _, err := mail.ParseAddress(in.Email); err != nil || len(in.Email) > 255 {
		return nil, 0, fmt.Errorf("%w: valid email is required", domain.ErrInvalidInput)
	}
	if len(in.Subject) > 200 {
		return nil, 0, fmt.Errorf("%w: subject must be at most 200 characters", domain.ErrInvalidInput)
	}
	if len(in.Message) < 10 || len(in.Message) > 5000 {
		return nil, 0, fmt.Errorf("%w: message must be between 10 and 5000 characters", domain.ErrInvalidInput)
	}

	ipHash := domain.HashIP(clientIP, s.ipSalt)

	// Enforce Redis anti-spam rate limit (fail-open if Redis is temporarily unreachable).
	rlKey := "rl:contact:" + ipHash
	rlRes, err := s.limiter.Allow(ctx, rlKey, contactRateLimitMax, contactRateLimitWindow)
	if err != nil {
		s.logger.Warn("redis rate limiter error, failing open", slog.String("error", err.Error()))
	} else if !rlRes.Allowed {
		return nil, rlRes.RetryAfter, domain.ErrRateLimited
	}

	saved, err := s.repo.Create(ctx, domain.ContactMessage{
		Name:      in.Name,
		Email:     in.Email,
		Subject:   in.Subject,
		Message:   in.Message,
		IPHash:    ipHash,
		UserAgent: truncate(userAgent, 512),
	})
	if err != nil {
		return nil, 0, err
	}

	// Send real-time Telegram alert asynchronously.
	s.workerPool.Submit(func(jobCtx context.Context) {
		subject := saved.Subject
		if subject == "" {
			subject = "(no subject)"
		}
		preview := truncate(saved.Message, 400)
		msg := fmt.Sprintf(
			"<b>New Portfolio Message!</b>\nFrom: %s (%s)\nSubject: %s\n\n%s",
			notifier.EscapeHTML(saved.Name),
			notifier.EscapeHTML(saved.Email),
			notifier.EscapeHTML(subject),
			notifier.EscapeHTML(preview),
		)
		if err := s.notifier.Send(jobCtx, msg); err != nil {
			s.logger.Warn("failed to send telegram contact alert", slog.String("error", err.Error()))
		}
	})

	return saved, 0, nil
}

func (s *ContactService) ListMessages(ctx context.Context, limit int) ([]domain.ContactMessage, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return s.repo.List(ctx, limit)
}
