package notifier

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

type stubBotLinkService struct {
	created []domain.CreateLinkInput
	deleted []string
	links   []domain.Link
	summary *domain.AnalyticsSummary
}

func (s *stubBotLinkService) CreateLink(_ context.Context, in domain.CreateLinkInput) (*domain.Link, error) {
	s.created = append(s.created, in)
	return &domain.Link{Slug: in.Slug, TargetURL: in.TargetURL, Label: in.Label}, nil
}

func (s *stubBotLinkService) ListLinks(_ context.Context) ([]domain.Link, error) {
	return s.links, nil
}

func (s *stubBotLinkService) DeleteLink(_ context.Context, slug string) error {
	s.deleted = append(s.deleted, slug)
	return nil
}

func (s *stubBotLinkService) GetAnalytics(_ context.Context, days int) (*domain.AnalyticsSummary, error) {
	if s.summary != nil {
		return s.summary, nil
	}
	return &domain.AnalyticsSummary{PeriodDays: days, TotalClicks: 12, UniqueVisitors: 5, TotalCVDownload: 3}, nil
}

type captureNotifier struct {
	sent []string
}

func (c *captureNotifier) Send(_ context.Context, message string) error {
	c.sent = append(c.sent, message)
	return nil
}

func TestTelegramBot_CommandsAndAuthGuard(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := &stubBotLinkService{
		links: []domain.Link{{Slug: "linkedin", Label: "LinkedIn Profile"}},
	}
	capNotif := &captureNotifier{}
	bot := NewTelegramBot("fake-token", "123456", "https://go.muharferdiansyah.my.id", svc, capNotif, logger)

	t.Run("ignores unauthorized chat ID", func(t *testing.T) {
		bot.handleMessage(context.Background(), "999999", "/stats")
		if len(capNotif.sent) != 0 {
			t.Fatalf("expected 0 replies for unauthorized user, got %d", len(capNotif.sent))
		}
	})

	t.Run("newlink with porto shortcut", func(t *testing.T) {
		bot.handleMessage(context.Background(), "123456", "/newlink goto porto PT GoTo - Backend")
		if len(svc.created) != 1 {
			t.Fatalf("expected 1 created link, got %d", len(svc.created))
		}
		if svc.created[0].TargetURL != "https://muharferdiansyah.my.id" {
			t.Errorf("expected porto shortcut target URL, got %q", svc.created[0].TargetURL)
		}
		if svc.created[0].Label != "PT GoTo - Backend" {
			t.Errorf("unexpected label %q", svc.created[0].Label)
		}
		if len(capNotif.sent) == 0 || !strings.Contains(capNotif.sent[len(capNotif.sent)-1], "https://go.muharferdiansyah.my.id/goto") {
			t.Errorf("expected reply containing created short URL")
		}
	})

	t.Run("stats returns summary", func(t *testing.T) {
		bot.handleMessage(context.Background(), "123456", "/stats 7")
		last := capNotif.sent[len(capNotif.sent)-1]
		if !strings.Contains(last, "Last 7 Days") || !strings.Contains(last, "Total Clicks: <b>12</b>") {
			t.Errorf("unexpected stats reply: %s", last)
		}
	})

	t.Run("del deletes link", func(t *testing.T) {
		bot.handleMessage(context.Background(), "123456", "/del goto")
		if len(svc.deleted) != 1 || svc.deleted[0] != "goto" {
			t.Errorf("expected slug 'goto' deleted, got %v", svc.deleted)
		}
	})
}
