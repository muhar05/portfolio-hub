package notifier

import (
	"strings"
	"testing"
	"time"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

func TestNextMonday8AM(t *testing.T) {
	wib := time.FixedZone("WIB", 7*60*60)

	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "Sunday afternoon schedules tomorrow Monday 08:00",
			now:  time.Date(2026, 12, 27, 14, 0, 0, 0, wib), // Sunday
			want: time.Date(2026, 12, 28, 8, 0, 0, 0, wib),  // Monday
		},
		{
			name: "Monday before 08:00 schedules same day 08:00",
			now:  time.Date(2026, 12, 28, 7, 30, 0, 0, wib),
			want: time.Date(2026, 12, 28, 8, 0, 0, 0, wib),
		},
		{
			name: "Monday at 08:00 schedules next week Monday 08:00",
			now:  time.Date(2026, 12, 28, 8, 0, 0, 0, wib),
			want: time.Date(2027, 1, 4, 8, 0, 0, 0, wib),
		},
		{
			name: "Wednesday schedules next Monday 08:00",
			now:  time.Date(2026, 12, 30, 10, 15, 0, 0, wib),
			want: time.Date(2027, 1, 4, 8, 0, 0, 0, wib),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := NextMonday8AM(tc.now)
			if !got.Equal(tc.want) {
				t.Errorf("NextMonday8AM(%v) = %v, want %v", tc.now, got, tc.want)
			}
		})
	}
}

func TestFormatWeeklyDigest(t *testing.T) {
	summary := &domain.AnalyticsSummary{
		PeriodDays:      7,
		TotalClicks:     9,
		UniqueVisitors:  4,
		TotalCVDownload: 2,
		TotalContacts:   1,
		Links: []domain.LinkStat{
			{Slug: "linkedin", Label: "LinkedIn Profile", TotalClicks: 6, UniqueVisitors: 3},
			{Slug: "unused", Label: "Unused", TotalClicks: 0, UniqueVisitors: 0},
		},
	}

	msg := FormatWeeklyDigest(summary)
	if !strings.Contains(msg, "Weekly Portfolio Digest") {
		t.Errorf("missing header in digest: %s", msg)
	}
	if !strings.Contains(msg, "/linkedin") {
		t.Errorf("expected active link /linkedin in digest: %s", msg)
	}
	if strings.Contains(msg, "/unused") {
		t.Errorf("did not expect 0-click link in weekly digest: %s", msg)
	}
}
