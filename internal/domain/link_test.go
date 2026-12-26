package domain

import "testing"

func TestIsValidSlug(t *testing.T) {
	tests := []struct {
		name string
		slug string
		want bool
	}{
		{"simple lowercase", "gst", true},
		{"with dash and number", "gojek-2026_be", true},
		{"reserved api", "api", false},
		{"reserved healthz", "healthz", false},
		{"reserved docs", "docs", false},
		{"uppercase invalid", "GST", false},
		{"leading dash invalid", "-gst", false},
		{"contains slash", "a/b", false},
		{"empty", "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsValidSlug(tc.slug); got != tc.want {
				t.Errorf("IsValidSlug(%q) = %v, want %v", tc.slug, got, tc.want)
			}
		})
	}
}

func TestHashIP(t *testing.T) {
	h1 := HashIP("1.2.3.4", "salt-a")
	h2 := HashIP("1.2.3.4", "salt-a")
	h3 := HashIP("1.2.3.4", "salt-b")

	if len(h1) != 64 {
		t.Fatalf("expected 64-char sha256 hex digest, got %d", len(h1))
	}
	if h1 != h2 {
		t.Errorf("expected deterministic hash for same IP & salt")
	}
	if h1 == h3 {
		t.Errorf("expected different hash when salt changes")
	}
}

func TestDetectDeviceType(t *testing.T) {
	tests := []struct {
		ua   string
		want string
	}{
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", "desktop"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile", "mobile"},
		{"Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X)", "tablet"},
		{"WhatsApp/2.23.20.0", "bot"},
		{"LinkedInBot/1.0", "bot"},
		{"curl/8.4.0", "bot"},
		{"", "unknown"},
	}

	for _, tc := range tests {
		if got := DetectDeviceType(tc.ua); got != tc.want {
			t.Errorf("DetectDeviceType(%q) = %q, want %q", tc.ua, got, tc.want)
		}
	}
}
