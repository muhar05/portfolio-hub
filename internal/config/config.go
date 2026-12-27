package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	AppEnv         string
	AppPort        string
	LogLevel       string
	APIKey         string
	IPHashSalt     string
	AllowedOrigins []string

	DatabaseURL string

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	TelegramBotToken   string
	TelegramChatID     string
	TelegramBotPolling bool

	CVFilePath string
	CVVersion  string

	ShutdownTimeout time.Duration
}

// Load reads .env (if present, ignored in production) and validates required env vars.
func Load() (*Config, error) {
	// Best-effort load .env for local development; ignore error if file does not exist.
	_ = godotenv.Load()

	redisDB, err := strconv.Atoi(getEnv("REDIS_DB", "0"))
	if err != nil {
		return nil, fmt.Errorf("invalid REDIS_DB: %w", err)
	}

	cfg := &Config{
		AppEnv:           getEnv("APP_ENV", "development"),
		AppPort:          getEnv("APP_PORT", "8080"),
		LogLevel:         getEnv("LOG_LEVEL", "info"),
		APIKey:           os.Getenv("API_KEY"),
		IPHashSalt:       getEnv("IP_HASH_SALT", "dev-salt"),
		AllowedOrigins:   splitCSV(getEnv("ALLOWED_ORIGINS", "https://muharferdiansyah.my.id")),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		RedisAddr:        getEnv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:    os.Getenv("REDIS_PASSWORD"),
		RedisDB:          redisDB,
		TelegramBotToken:   os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramChatID:     os.Getenv("TELEGRAM_CHAT_ID"),
		TelegramBotPolling: strings.EqualFold(getEnv("TELEGRAM_BOT_POLLING", "false"), "true"),
		CVFilePath:       getEnv("CV_FILE_PATH", "./assets/cv/MUHAR_FERDIANSYAH.pdf"),
		CVVersion:        getEnv("CV_VERSION", "latest"),
		ShutdownTimeout:  10 * time.Second,
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.APIKey == "" {
		return fmt.Errorf("API_KEY is required")
	}
	return nil
}

func getEnv(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
