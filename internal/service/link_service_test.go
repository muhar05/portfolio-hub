package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/muhar05/portfolio-hub/internal/domain"
	"github.com/muhar05/portfolio-hub/internal/notifier"
	redisrepo "github.com/muhar05/portfolio-hub/internal/repository/redis"
)

type mockLinkRepo struct {
	mu     sync.Mutex
	links  map[string]*domain.Link
	clicks []domain.LinkClick
	dbHits int
}

func newMockLinkRepo() *mockLinkRepo {
	return &mockLinkRepo{links: make(map[string]*domain.Link)}
}

func (m *mockLinkRepo) Create(_ context.Context, in domain.CreateLinkInput) (*domain.Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.links[in.Slug]; exists {
		return nil, domain.ErrSlugAlreadyExists
	}
	l := &domain.Link{ID: int64(len(m.links) + 1), Slug: in.Slug, TargetURL: in.TargetURL, Label: in.Label, IsActive: true}
	m.links[in.Slug] = l
	return l, nil
}

func (m *mockLinkRepo) GetActiveBySlug(_ context.Context, slug string) (*domain.Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dbHits++
	l, ok := m.links[slug]
	if !ok || !l.IsActive {
		return nil, domain.ErrLinkNotFound
	}
	return l, nil
}

func (m *mockLinkRepo) List(_ context.Context) ([]domain.Link, error) { return nil, nil }
func (m *mockLinkRepo) Update(_ context.Context, _ string, _ domain.UpdateLinkInput) (*domain.Link, error) {
	return nil, nil
}
func (m *mockLinkRepo) Delete(_ context.Context, slug string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.links, slug)
	return nil
}
func (m *mockLinkRepo) RecordClick(_ context.Context, click domain.LinkClick) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clicks = append(m.clicks, click)
	return nil
}
func (m *mockLinkRepo) GetAnalytics(_ context.Context, days int) (*domain.AnalyticsSummary, error) {
	return &domain.AnalyticsSummary{PeriodDays: days}, nil
}

type mockLinkCache struct {
	mu       sync.Mutex
	items    map[string]*domain.CachedLink
	notFound map[string]bool
}

func newMockLinkCache() *mockLinkCache {
	return &mockLinkCache{
		items:    make(map[string]*domain.CachedLink),
		notFound: make(map[string]bool),
	}
}

func (c *mockLinkCache) Get(_ context.Context, slug string) (*domain.CachedLink, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.notFound[slug] {
		return nil, domain.ErrLinkNotFound
	}
	if v, ok := c.items[slug]; ok {
		return v, nil
	}
	return nil, redisrepo.ErrCacheMiss
}

func (c *mockLinkCache) Set(_ context.Context, link domain.CachedLink) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := link
	c.items[link.Slug] = &cp
	delete(c.notFound, link.Slug)
	return nil
}

func (c *mockLinkCache) SetNotFound(_ context.Context, slug string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notFound[slug] = true
	return nil
}

func (c *mockLinkCache) Invalidate(_ context.Context, slug string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, slug)
	delete(c.notFound, slug)
	return nil
}

type spyNotifier struct {
	mu       sync.Mutex
	messages []string
}

func (s *spyNotifier) Send(_ context.Context, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = append(s.messages, msg)
	return nil
}

func TestLinkService_ResolveAndTrack_CacheAsideAndAsync(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := newMockLinkRepo()
	cache := newMockLinkCache()
	spy := &spyNotifier{}
	wp := notifier.NewWorkerPool(2, 16, logger)

	svc := NewLinkService(repo, cache, wp, spy, "test-salt", logger)

	_, err := svc.CreateLink(context.Background(), domain.CreateLinkInput{
		Slug:      "gst",
		TargetURL: "https://muharferdiansyah.my.id",
		Label:     "PT GST",
	})
	if err != nil {
		t.Fatalf("CreateLink failed: %v", err)
	}

	// First resolve: cache miss -> DB hit -> cached
	target, err := svc.ResolveAndTrack(context.Background(), "gst", "10.0.0.1", "Mozilla/5.0 (Macintosh)", "https://linkedin.com")
	if err != nil || target != "https://muharferdiansyah.my.id" {
		t.Fatalf("unexpected resolve result: target=%q err=%v", target, err)
	}

	// Second resolve (bot UA): cache hit (no extra DB hit), skips Telegram alert
	target2, err := svc.ResolveAndTrack(context.Background(), "gst", "10.0.0.2", "WhatsApp/2.23", "")
	if err != nil || target2 != "https://muharferdiansyah.my.id" {
		t.Fatalf("unexpected second resolve result: target=%q err=%v", target2, err)
	}

	// Drain worker pool so async assertions are deterministic
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	wp.Shutdown(ctx)

	if repo.dbHits != 1 {
		t.Errorf("expected 1 DB hit due to Redis cache, got %d", repo.dbHits)
	}
	if len(repo.clicks) != 2 {
		t.Errorf("expected 2 recorded clicks in DB, got %d", len(repo.clicks))
	}
	if len(spy.messages) != 1 {
		t.Errorf("expected 1 Telegram notification (bot skipped), got %d", len(spy.messages))
	}
}

func TestLinkService_CreateLink_Validation(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	wp := notifier.NewWorkerPool(1, 4, logger)
	defer wp.Shutdown(context.Background())

	svc := NewLinkService(newMockLinkRepo(), newMockLinkCache(), wp, notifier.NoopNotifier{}, "salt", logger)

	if _, err := svc.CreateLink(context.Background(), domain.CreateLinkInput{
		Slug:      "api",
		TargetURL: "https://muharferdiansyah.my.id",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for reserved slug, got %v", err)
	}

	if _, err := svc.CreateLink(context.Background(), domain.CreateLinkInput{
		Slug:      "valid-slug",
		TargetURL: "javascript:alert(1)",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for non-http URL, got %v", err)
	}
}
