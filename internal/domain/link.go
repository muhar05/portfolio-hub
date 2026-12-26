package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	ErrLinkNotFound      = errors.New("link not found")
	ErrSlugAlreadyExists = errors.New("slug already exists")
	ErrInvalidInput      = errors.New("invalid input")
)

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// ReservedSlugs prevents short links from colliding with API or system routes.
var ReservedSlugs = map[string]struct{}{
	"api":         {},
	"healthz":     {},
	"docs":        {},
	"favicon.ico": {},
	"robots.txt":  {},
}

// Link represents a tracked short link created for a recruiter or application.
type Link struct {
	ID        int64      `json:"id"`
	Slug      string     `json:"slug"`
	TargetURL string     `json:"target_url"`
	Label     string     `json:"label"`
	Notes     string     `json:"notes"`
	IsActive  bool       `json:"is_active"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// CachedLink is the compact payload stored in Redis for fast redirects.
type CachedLink struct {
	ID        int64  `json:"id"`
	Slug      string `json:"slug"`
	TargetURL string `json:"target_url"`
	Label     string `json:"label"`
}

// LinkClick represents a single click event on a short link.
type LinkClick struct {
	ID         int64     `json:"id"`
	LinkID     int64     `json:"link_id"`
	Slug       string    `json:"slug"`
	IPHash     string    `json:"ip_hash"`
	UserAgent  string    `json:"user_agent"`
	DeviceType string    `json:"device_type"`
	Referer    string    `json:"referer"`
	ClickedAt  time.Time `json:"clicked_at"`
}

// CreateLinkInput holds validated input to create a new short link.
type CreateLinkInput struct {
	Slug      string     `json:"slug"`
	TargetURL string     `json:"target_url"`
	Label     string     `json:"label"`
	Notes     string     `json:"notes"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// UpdateLinkInput holds partial fields for updating an existing short link.
type UpdateLinkInput struct {
	TargetURL *string    `json:"target_url,omitempty"`
	Label     *string    `json:"label,omitempty"`
	Notes     *string    `json:"notes,omitempty"`
	IsActive  *bool      `json:"is_active,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// LinkStat summarizes click performance for a single slug/company.
type LinkStat struct {
	Slug           string     `json:"slug"`
	Label          string     `json:"label"`
	TargetURL      string     `json:"target_url"`
	IsActive       bool       `json:"is_active"`
	TotalClicks    int64      `json:"total_clicks"`
	UniqueVisitors int64      `json:"unique_visitors"`
	LastClickedAt  *time.Time `json:"last_clicked_at,omitempty"`
}

// AnalyticsSummary is the response payload for GET /api/analytics.
type AnalyticsSummary struct {
	PeriodDays      int              `json:"period_days"`
	TotalClicks     int64            `json:"total_clicks"`
	UniqueVisitors  int64            `json:"unique_visitors"`
	TotalCVDownload int64            `json:"total_cv_downloads"`
	TotalContacts   int64            `json:"total_contacts"`
	DeviceBreakdown map[string]int64 `json:"device_breakdown"`
	Links           []LinkStat       `json:"links"`
}

// IsValidSlug checks slug syntax and ensures it is not a reserved route.
func IsValidSlug(slug string) bool {
	if !slugPattern.MatchString(slug) {
		return false
	}
	_, reserved := ReservedSlugs[slug]
	return !reserved
}

// HashIP returns a salted SHA-256 hex digest of a client IP for privacy-safe analytics.
func HashIP(ip, salt string) string {
	sum := sha256.Sum256([]byte(salt + ":" + strings.TrimSpace(ip)))
	return hex.EncodeToString(sum[:])
}

// DetectDeviceType classifies User-Agent into bot, tablet, mobile, desktop, or unknown.
func DetectDeviceType(ua string) string {
	lower := strings.ToLower(ua)
	if lower == "" {
		return "unknown"
	}

	botKeywords := []string{
		"bot", "crawler", "spider", "slurp", "whatsapp", "telegrambot",
		"linkedinbot", "facebookexternalhit", "twitterbot", "discordbot",
		"slackbot", "curl/", "wget/", "python-requests", "go-http-client",
	}
	for _, kw := range botKeywords {
		if strings.Contains(lower, kw) {
			return "bot"
		}
	}

	if strings.Contains(lower, "ipad") || strings.Contains(lower, "tablet") {
		return "tablet"
	}
	if strings.Contains(lower, "mobile") || strings.Contains(lower, "iphone") || strings.Contains(lower, "android") {
		return "mobile"
	}
	if strings.Contains(lower, "mozilla") || strings.Contains(lower, "windows") || strings.Contains(lower, "macintosh") || strings.Contains(lower, "linux") {
		return "desktop"
	}
	return "unknown"
}
