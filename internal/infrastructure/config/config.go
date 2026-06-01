package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Config - типобезопасная конфигурация приложения
type Config struct {
	TelegramToken string
	LogLevel      string
	GitHubToken   string
	DatabaseURL   string
	AccessType    string

	BotHTTPAddr          string
	BotGRPCAddr          string
	BotTransport         string
	BotURL               string
	ScrapperHTTPAddr     string
	ScrapperGRPCAddr     string
	ScrapperTransport    string
	ScrapperURL          string
	GitHubBaseURL        string
	StackOverflowBaseURL string
	CheckInterval        time.Duration
	CheckBatchSize       int
	CheckWorkers         int
}

const (
	defaultLogLevel         = "info"
	defaultDatabaseURL      = "postgres://postgres:postgres@localhost:5432/link_tracker?sslmode=disable"
	defaultBotHTTPAddr      = ":8081"
	defaultBotGRPCAddr      = ":8091"
	defaultBotURL           = "http://localhost:8081"
	defaultScrapperHTTPAddr = ":8080"
	defaultScrapperGRPCAddr = ":8090"
	defaultScrapperURL      = "http://localhost:8080"
	defaultGitHubBaseURL    = "https://api.github.com"
	defaultStackOverflowURL = "https://api.stackexchange.com/2.3"
	defaultCheckInterval    = time.Minute
	defaultCheckBatchSize   = 100
	defaultCheckWorkers     = 4
	minCheckBatchSize       = 50
	maxCheckBatchSize       = 500
)

// Load загружает конфигурацию для bot и требует Telegram-токен
func Load() (*Config, error) {
	return load(true)
}

// LoadBot загружает конфигурацию для bot и требует Telegram-токен
func LoadBot() (*Config, error) {
	return load(true)
}

// LoadScrapper загружает конфигурацию для scrapper без требования Telegram-токена
func LoadScrapper() (*Config, error) {
	return load(false)
}

func load(requireToken bool) (*Config, error) {
	token := strings.TrimSpace(os.Getenv("APP_TELEGRAM_TOKEN"))
	if requireToken && token == "" {
		return nil, errors.New("APP_TELEGRAM_TOKEN environment variable is required")
	}

	level := strings.ToLower(strings.TrimSpace(os.Getenv("LOG_LEVEL")))
	if level == "" {
		level = defaultLogLevel
	}

	validLevels := map[string]bool{"debug": true, defaultLogLevel: true, "warn": true, "error": true}
	if !validLevels[level] {
		level = defaultLogLevel
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		databaseURL = defaultDatabaseURL
	}

	accessType := NormalizeAccessType(os.Getenv("ACCESS_TYPE"))
	checkBatchSize := normalizeBatchSize(os.Getenv("SCRAPPER_BATCH_SIZE"), defaultCheckBatchSize)
	checkWorkers := normalizePositiveInt(os.Getenv("SCRAPPER_WORKERS"), defaultCheckWorkers)
	checkInterval := normalizeDurationSeconds(os.Getenv("SCRAPPER_INTERVAL_SECONDS"), defaultCheckInterval)

	return &Config{
		TelegramToken:        token,
		LogLevel:             level,
		GitHubToken:          strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		DatabaseURL:          databaseURL,
		AccessType:           accessType,
		BotHTTPAddr:          envOrDefault("BOT_HTTP_ADDR", defaultBotHTTPAddr),
		BotGRPCAddr:          envOrDefault("BOT_GRPC_ADDR", defaultBotGRPCAddr),
		BotTransport:         normalizeTransport(os.Getenv("BOT_TRANSPORT")),
		BotURL:               envOrDefault("BOT_URL", defaultBotURL),
		ScrapperHTTPAddr:     envOrDefault("SCRAPPER_HTTP_ADDR", defaultScrapperHTTPAddr),
		ScrapperGRPCAddr:     envOrDefault("SCRAPPER_GRPC_ADDR", defaultScrapperGRPCAddr),
		ScrapperTransport:    normalizeTransport(os.Getenv("SCRAPPER_TRANSPORT")),
		ScrapperURL:          envOrDefault("SCRAPPER_URL", defaultScrapperURL),
		GitHubBaseURL:        envOrDefault("GITHUB_API_BASE_URL", defaultGitHubBaseURL),
		StackOverflowBaseURL: envOrDefault("STACKOVERFLOW_API_BASE_URL", defaultStackOverflowURL),
		CheckInterval:        checkInterval,
		CheckBatchSize:       checkBatchSize,
		CheckWorkers:         checkWorkers,
	}, nil
}

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func NormalizeAccessType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "orm":
		return "orm"
	default:
		return "sql"
	}
}

func normalizeTransport(raw string) string {
	transport := strings.ToLower(strings.TrimSpace(raw))
	if transport == "" {
		return "http"
	}
	return transport
}

func normalizePositiveInt(raw string, fallback int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	var parsed int
	if _, err := fmt.Sscan(raw, &parsed); err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func normalizeBatchSize(raw string, fallback int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}

	var parsed int
	if _, err := fmt.Sscan(raw, &parsed); err != nil {
		return fallback
	}
	if parsed < minCheckBatchSize {
		return minCheckBatchSize
	}
	if parsed > maxCheckBatchSize {
		return maxCheckBatchSize
	}
	return parsed
}

func normalizeDurationSeconds(raw string, fallback time.Duration) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}

	var parsed int
	if _, err := fmt.Sscan(raw, &parsed); err != nil || parsed <= 0 {
		return fallback
	}
	return time.Duration(parsed) * time.Second
}
