package config

import (
	"errors"
	"os"
	"strings"
)

// Config - типобезопасная конфигурация приложения
type Config struct {
	TelegramToken string
	LogLevel      string
	GitHubToken   string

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
}

// Load загружает конфигурацию для bot-приложения.
func Load() (*Config, error) {
	return load(true)
}

// LoadBot загружает конфигурацию для bot-приложения.
func LoadBot() (*Config, error) {
	return load(true)
}

// LoadScrapper загружает конфигурацию для scrapper-приложения.
func LoadScrapper() (*Config, error) {
	return load(false)
}

func load(requireTelegramToken bool) (*Config, error) {
	cfg := &Config{
		LogLevel:             normalizeLogLevel(os.Getenv("LOG_LEVEL")),
		GitHubToken:          strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		BotHTTPAddr:          envOrDefault("BOT_HTTP_ADDR", ":8081"),
		BotGRPCAddr:          envOrDefault("BOT_GRPC_ADDR", ":8091"),
		BotTransport:         normalizeTransport(os.Getenv("BOT_TRANSPORT")),
		BotURL:               envOrDefault("BOT_URL", "http://localhost:8081"),
		ScrapperHTTPAddr:     envOrDefault("SCRAPPER_HTTP_ADDR", ":8080"),
		ScrapperGRPCAddr:     envOrDefault("SCRAPPER_GRPC_ADDR", ":8090"),
		ScrapperTransport:    normalizeTransport(os.Getenv("SCRAPPER_TRANSPORT")),
		ScrapperURL:          envOrDefault("SCRAPPER_URL", "http://localhost:8080"),
		GitHubBaseURL:        envOrDefault("GITHUB_API_BASE_URL", "https://api.github.com"),
		StackOverflowBaseURL: envOrDefault("STACKOVERFLOW_API_BASE_URL", "https://api.stackexchange.com/2.3"),
	}

	if requireTelegramToken {
		cfg.TelegramToken = strings.TrimSpace(os.Getenv("APP_TELEGRAM_TOKEN"))
		if cfg.TelegramToken == "" {
			return nil, errors.New("APP_TELEGRAM_TOKEN environment variable is required")
		}
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func normalizeLogLevel(raw string) string {
	level := strings.ToLower(strings.TrimSpace(raw))
	if level == "" {
		return "info"
	}

	validLevels := map[string]bool{"debug": true, "info": true, "warn": true, "error": true}
	if !validLevels[level] {
		return "info"
	}
	return level
}

func normalizeTransport(raw string) string {
	transport := strings.ToLower(strings.TrimSpace(raw))
	if transport == "" {
		return "http"
	}
	return transport
}
