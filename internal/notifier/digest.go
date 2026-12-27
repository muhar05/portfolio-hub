package notifier

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

// DigestAnalyticsProvider fetches the 7-day analytics summary for the weekly digest.
type DigestAnalyticsProvider interface {
	GetAnalytics(ctx context.Context, days int) (*domain.AnalyticsSummary, error)
}

// WeeklyDigest sends an automated Telegram summary every Monday at 08:00 WIB (Asia/Jakarta).
type WeeklyDigest struct {
	provider DigestAnalyticsProvider
	notifier Notifier
	location *time.Location
	logger   *slog.Logger
}

// NewWeeklyDigest creates a WeeklyDigest scheduler in Asia/Jakarta timezone (falls back to UTC+7).
func NewWeeklyDigest(provider DigestAnalyticsProvider, alertNotifier Notifier, logger *slog.Logger) *WeeklyDigest {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}
	return &WeeklyDigest{
		provider: provider,
		notifier: alertNotifier,
		location: loc,
		logger:   logger,
	}
}

// Run blocks until ctx is canceled, sending the weekly digest every Monday at 08:00 WIB.
func (d *WeeklyDigest) Run(ctx context.Context) {
	d.logger.Info("weekly telegram digest scheduler started", slog.String("schedule", "Monday 08:00 WIB"))

	for {
		now := time.Now().In(d.location)
		nextRun := NextMonday8AM(now)
		wait := time.Until(nextRun)

		d.logger.Info("next weekly digest scheduled", slog.String("next_run", nextRun.Format(time.RFC3339)))

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			d.logger.Info("weekly telegram digest scheduler stopped")
			return
		case <-timer.C:
			d.SendNow(ctx)
		}
	}
}

// SendNow fetches the last 7 days of analytics and sends the formatted digest via Telegram.
func (d *WeeklyDigest) SendNow(ctx context.Context) {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	summary, err := d.provider.GetAnalytics(reqCtx, 7)
	if err != nil {
		d.logger.Error("weekly digest failed to query analytics", slog.String("error", err.Error()))
		return
	}

	msg := FormatWeeklyDigest(summary)
	if err := d.notifier.Send(reqCtx, msg); err != nil {
		d.logger.Warn("weekly digest failed to send telegram message", slog.String("error", err.Error()))
		return
	}
	d.logger.Info("weekly telegram digest sent")
}

// NextMonday8AM returns the next Monday at 08:00:00 in now's timezone.
func NextMonday8AM(now time.Time) time.Time {
	daysUntilMonday := (int(time.Monday) - int(now.Weekday()) + 7) % 7
	candidate := time.Date(now.Year(), now.Month(), now.Day()+daysUntilMonday, 8, 0, 0, 0, now.Location())
	if !candidate.After(now) {
		candidate = candidate.AddDate(0, 0, 7)
	}
	return candidate
}

// FormatWeeklyDigest builds an HTML-formatted 7-day portfolio summary for Telegram.
func FormatWeeklyDigest(summary *domain.AnalyticsSummary) string {
	var sb strings.Builder
	sb.WriteString("<b>Weekly Portfolio Digest (Last 7 Days)</b>\n\n")
	sb.WriteString(fmt.Sprintf("Link Clicks: <b>%d</b> (Unique: %d)\n", summary.TotalClicks, summary.UniqueVisitors))
	sb.WriteString(fmt.Sprintf("CV Downloads: <b>%d</b>\n", summary.TotalCVDownload))
	sb.WriteString(fmt.Sprintf("Contact Messages: <b>%d</b>\n", summary.TotalContacts))

	var activeLinks []domain.LinkStat
	for _, l := range summary.Links {
		if l.TotalClicks > 0 {
			activeLinks = append(activeLinks, l)
		}
	}

	if len(activeLinks) > 0 {
		sb.WriteString("\n<b>Active Links This Week:</b>\n")
		limit := len(activeLinks)
		if limit > 8 {
			limit = 8
		}
		for i := 0; i < limit; i++ {
			l := activeLinks[i]
			label := l.Label
			if label != "" {
				label = " (" + EscapeHTML(label) + ")"
			}
			sb.WriteString(fmt.Sprintf("• <code>/%s</code>%s: <b>%d</b> clicks (%d unique)\n",
				EscapeHTML(l.Slug), label, l.TotalClicks, l.UniqueVisitors))
		}
	} else {
		sb.WriteString("\n<i>No link clicks recorded this week yet.</i>")
	}

	return sb.String()
}
