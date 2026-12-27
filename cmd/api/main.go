package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/muhar05/portfolio-hub/internal/config"
	"github.com/muhar05/portfolio-hub/internal/notifier"
	"github.com/muhar05/portfolio-hub/internal/repository/postgres"
	redisrepo "github.com/muhar05/portfolio-hub/internal/repository/redis"
	"github.com/muhar05/portfolio-hub/internal/service"
	transporthttp "github.com/muhar05/portfolio-hub/internal/transport/http"
	"github.com/muhar05/portfolio-hub/internal/transport/http/handler"
	"github.com/muhar05/portfolio-hub/migrations"
)

// redisPinger adapts go-redis.Client to handler.Pinger.
type redisPinger struct {
	client *goredis.Client
}

func (p redisPinger) Ping(ctx context.Context) error {
	return p.client.Ping(ctx).Err()
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load config", slog.String("error", err.Error()))
		os.Exit(1)
	}

	ctx := context.Background()

	dbPool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to postgres", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer dbPool.Close()

	if err := postgres.RunMigrations(ctx, dbPool, migrations.FS); err != nil {
		logger.Error("failed to run database migrations", slog.String("error", err.Error()))
		os.Exit(1)
	}
	logger.Info("database migrations applied")

	redisClient, err := redisrepo.NewClient(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		logger.Error("failed to connect to redis", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer func() { _ = redisClient.Close() }()

	// Real-time notifier (falls back to NoopNotifier when Telegram env vars are unset)
	var alertNotifier notifier.Notifier = notifier.NoopNotifier{}
	if cfg.TelegramBotToken != "" && cfg.TelegramChatID != "" {
		alertNotifier = notifier.NewTelegramNotifier(cfg.TelegramBotToken, cfg.TelegramChatID)
		logger.Info("telegram notifier enabled")
	} else {
		logger.Info("telegram notifier disabled (set TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID to enable)")
	}

	workerPool := notifier.NewWorkerPool(4, 256, logger)

	// Repositories
	linkRepo := postgres.NewLinkRepo(dbPool)
	contactRepo := postgres.NewContactRepo(dbPool)
	cvRepo := postgres.NewCVRepo(dbPool)

	linkCache := redisrepo.NewLinkCache(redisClient)
	rateLimiter := redisrepo.NewRateLimiter(redisClient)

	// Services
	linkSvc := service.NewLinkService(linkRepo, linkCache, workerPool, alertNotifier, cfg.IPHashSalt, logger)
	contactSvc := service.NewContactService(contactRepo, rateLimiter, workerPool, alertNotifier, cfg.IPHashSalt, logger)
	cvSvc := service.NewCVService(cvRepo, workerPool, alertNotifier, cfg.CVFilePath, cfg.CVVersion, cfg.IPHashSalt, logger)

	// Start weekly digest & optional interactive Telegram command bot when credentials are set
	botCtx, cancelBot := context.WithCancel(context.Background())
	defer cancelBot()
	if cfg.TelegramBotToken != "" && cfg.TelegramChatID != "" {
		weeklyDigest := notifier.NewWeeklyDigest(linkSvc, alertNotifier, logger)
		go weeklyDigest.Run(botCtx)

		if cfg.TelegramBotPolling {
			tgBot := notifier.NewTelegramBot(
				cfg.TelegramBotToken,
				cfg.TelegramChatID,
				"https://go.muharferdiansyah.my.id",
				linkSvc,
				alertNotifier,
				logger,
			)
			go tgBot.Run(botCtx)
		} else {
			logger.Info("telegram command polling disabled (set TELEGRAM_BOT_POLLING=true with a dedicated bot token to enable)")
		}
	}

	router := transporthttp.NewRouter(transporthttp.RouterDeps{
		Logger:           logger,
		AllowedOrigins:   cfg.AllowedOrigins,
		APIKey:           cfg.APIKey,
		HealthHandler:    handler.NewHealthHandler(dbPool, redisPinger{client: redisClient}),
		LinkHandler:      handler.NewLinkHandler(linkSvc),
		AnalyticsHandler: handler.NewAnalyticsHandler(linkSvc),
		ContactHandler:   handler.NewContactHandler(contactSvc),
		CVHandler:        handler.NewCVHandler(cvSvc),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server starting",
			slog.String("env", cfg.AppEnv),
			slog.String("addr", srv.Addr),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		logger.Error("server error", slog.String("error", err.Error()))
		os.Exit(1)
	case sig := <-quit:
		logger.Info("shutdown signal received", slog.String("signal", sig.String()))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	// Stop Telegram bot polling first
	cancelBot()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful http shutdown failed", slog.String("error", err.Error()))
	}

	// Drain remaining async jobs before closing DB pool.
	workerPool.Shutdown(shutdownCtx)
	logger.Info("server stopped cleanly")
}
