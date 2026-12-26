//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/muhar05/portfolio-hub/internal/notifier"
	"github.com/muhar05/portfolio-hub/internal/repository/postgres"
	redisrepo "github.com/muhar05/portfolio-hub/internal/repository/redis"
	"github.com/muhar05/portfolio-hub/internal/service"
	transporthttp "github.com/muhar05/portfolio-hub/internal/transport/http"
	"github.com/muhar05/portfolio-hub/internal/transport/http/handler"
	"github.com/muhar05/portfolio-hub/migrations"
)

type redisPingAdapter struct{ c *goredis.Client }

func (a redisPingAdapter) Ping(ctx context.Context) error { return a.c.Ping(ctx).Err() }

func TestEndToEnd_PortfolioHub(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://portfolio:portfolio_dev_pass@127.0.0.1:5432/portfolio_hub?sslmode=disable"
	}
	redisAddr := os.Getenv("TEST_REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}

	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	if err := postgres.RunMigrations(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	rdb, err := redisrepo.NewClient(ctx, redisAddr, "", 0)
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	// Clean test slug & rate limit key before running
	_, _ = pool.Exec(ctx, `DELETE FROM links WHERE slug = 'itest-slug'`)
	_ = rdb.FlushDB(ctx).Err()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	wp := notifier.NewWorkerPool(2, 32, logger)
	const apiKey = "integration-test-key"

	linkSvc := service.NewLinkService(postgres.NewLinkRepo(pool), redisrepo.NewLinkCache(rdb), wp, notifier.NoopNotifier{}, "itest-salt", logger)
	contactSvc := service.NewContactService(postgres.NewContactRepo(pool), redisrepo.NewRateLimiter(rdb), wp, notifier.NoopNotifier{}, "itest-salt", logger)
	cvSvc := service.NewCVService(postgres.NewCVRepo(pool), wp, notifier.NoopNotifier{}, "./nonexistent.pdf", "v1", "itest-salt", logger)

	router := transporthttp.NewRouter(transporthttp.RouterDeps{
		Logger:           logger,
		AllowedOrigins:   []string{"https://muharferdiansyah.my.id"},
		APIKey:           apiKey,
		HealthHandler:    handler.NewHealthHandler(pool, redisPingAdapter{c: rdb}),
		LinkHandler:      handler.NewLinkHandler(linkSvc),
		AnalyticsHandler: handler.NewAnalyticsHandler(linkSvc),
		ContactHandler:   handler.NewContactHandler(contactSvc),
		CVHandler:        handler.NewCVHandler(cvSvc),
	})

	// 1. Healthcheck
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", rec.Code)
	}

	// 2. Create short link
	body := bytes.NewBufferString(`{"slug":"itest-slug","target_url":"https://muharferdiansyah.my.id","label":"Integration Co"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/links", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", apiKey)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/links = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}

	// 3. Redirect & track click
	req = httptest.NewRequest(http.MethodGet, "/itest-slug", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh)")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://muharferdiansyah.my.id" {
		t.Fatalf("GET /itest-slug = %d loc=%q", rec.Code, rec.Header().Get("Location"))
	}

	// 4. Contact rate limit (3 allowed, 4th -> 429)
	for i := 1; i <= 4; i++ {
		cBody := bytes.NewBufferString(`{"name":"Tester","email":"tester@example.com","message":"Hello from integration test suite!"}`)
		cReq := httptest.NewRequest(http.MethodPost, "/api/contact", cBody)
		cReq.Header.Set("Content-Type", "application/json")
		cReq.RemoteAddr = "203.0.113.10:12345"
		cRec := httptest.NewRecorder()
		router.ServeHTTP(cRec, cReq)

		want := http.StatusCreated
		if i == 4 {
			want = http.StatusTooManyRequests
		}
		if cRec.Code != want {
			t.Fatalf("POST /api/contact attempt %d = %d, want %d", i, cRec.Code, want)
		}
	}

	// Wait for async workers before querying analytics
	shutCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	wp.Shutdown(shutCtx)

	// 5. Analytics reflects click
	aReq := httptest.NewRequest(http.MethodGet, "/api/analytics?days=7", nil)
	aReq.Header.Set("X-API-Key", apiKey)
	aRec := httptest.NewRecorder()
	router.ServeHTTP(aRec, aReq)
	if aRec.Code != http.StatusOK {
		t.Fatalf("GET /api/analytics = %d, want 200", aRec.Code)
	}

	var parsed map[string]any
	if err := json.Unmarshal(aRec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("decode analytics json: %v", err)
	}
	if parsed["total_clicks"].(float64) < 1 {
		t.Errorf("expected at least 1 recorded click, got %v", parsed["total_clicks"])
	}

	// Cleanup test data
	_, _ = pool.Exec(ctx, `DELETE FROM links WHERE slug = 'itest-slug'`)
}
