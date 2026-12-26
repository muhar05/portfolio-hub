package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/muhar05/portfolio-hub/internal/domain"
	"github.com/muhar05/portfolio-hub/internal/notifier"
	redisrepo "github.com/muhar05/portfolio-hub/internal/repository/redis"
)

type mockContactRepo struct {
	saved []domain.ContactMessage
}

func (m *mockContactRepo) Create(_ context.Context, msg domain.ContactMessage) (*domain.ContactMessage, error) {
	msg.ID = int64(len(m.saved) + 1)
	m.saved = append(m.saved, msg)
	return &msg, nil
}

func (m *mockContactRepo) List(_ context.Context, _ int) ([]domain.ContactMessage, error) {
	return m.saved, nil
}

type mockRateLimiter struct {
	allowed    bool
	retryAfter time.Duration
}

func (m *mockRateLimiter) Allow(_ context.Context, _ string, _ int, _ time.Duration) (redisrepo.RateLimitResult, error) {
	return redisrepo.RateLimitResult{
		Allowed:    m.allowed,
		RetryAfter: m.retryAfter,
	}, nil
}

func TestContactService_Submit(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("honeypot silently ignores spam", func(t *testing.T) {
		repo := &mockContactRepo{}
		wp := notifier.NewWorkerPool(1, 4, logger)
		defer wp.Shutdown(context.Background())

		svc := NewContactService(repo, &mockRateLimiter{allowed: true}, wp, notifier.NoopNotifier{}, "salt", logger)
		saved, _, err := svc.Submit(context.Background(), domain.CreateContactInput{
			Name:    "Bot",
			Email:   "bot@spam.test",
			Message: "Buy cheap links now!",
			Website: "https://spam.test",
		}, "1.2.3.4", "BotUA")

		if err != nil || saved != nil {
			t.Fatalf("expected nil saved & nil err for honeypot, got saved=%v err=%v", saved, err)
		}
		if len(repo.saved) != 0 {
			t.Errorf("honeypot submission must not be persisted")
		}
	})

	t.Run("rate limit rejects request", func(t *testing.T) {
		repo := &mockContactRepo{}
		wp := notifier.NewWorkerPool(1, 4, logger)
		defer wp.Shutdown(context.Background())

		svc := NewContactService(repo, &mockRateLimiter{allowed: false, retryAfter: 5 * time.Minute}, wp, notifier.NoopNotifier{}, "salt", logger)
		_, retryAfter, err := svc.Submit(context.Background(), domain.CreateContactInput{
			Name:    "Budi",
			Email:   "budi@company.com",
			Message: "Halo Muhar, ini pesan valid lebih dari 10 karakter.",
		}, "1.2.3.4", "Mozilla/5.0")

		if !errors.Is(err, domain.ErrRateLimited) {
			t.Fatalf("expected ErrRateLimited, got %v", err)
		}
		if retryAfter != 5*time.Minute {
			t.Errorf("expected retryAfter 5m, got %v", retryAfter)
		}
	})

	t.Run("valid submission saves and notifies", func(t *testing.T) {
		repo := &mockContactRepo{}
		spy := &spyNotifier{}
		wp := notifier.NewWorkerPool(1, 4, logger)

		svc := NewContactService(repo, &mockRateLimiter{allowed: true}, wp, spy, "salt", logger)
		saved, _, err := svc.Submit(context.Background(), domain.CreateContactInput{
			Name:    "Budi Recruiter",
			Email:   "budi@company.com",
			Subject: "Backend Role",
			Message: "Halo Muhar, kami tertarik mengundang kamu interview.",
		}, "1.2.3.4", "Mozilla/5.0")

		wp.Shutdown(context.Background())

		if err != nil || saved == nil || saved.ID != 1 {
			t.Fatalf("expected saved message ID 1, got saved=%v err=%v", saved, err)
		}
		if len(spy.messages) != 1 {
			t.Errorf("expected 1 Telegram notification, got %d", len(spy.messages))
		}
	})
}
