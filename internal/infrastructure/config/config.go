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
	DatabaseURL   string
	AccessType    string
}

const defaultDatabaseURL = "postgres://postgres:postgres@localhost:5432/link_tracker?sslmode=disable"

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
		level = "info"
	}

	validLevels := map[string]bool{"debug": true, "info": true, "warn": true, "error": true}
	if !validLevels[level] {
		level = "info"
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		databaseURL = defaultDatabaseURL
	}

	accessType := normalizeAccessType(os.Getenv("ACCESS_TYPE"))

	return &Config{
		TelegramToken: token,
		LogLevel:      level,
		DatabaseURL:   databaseURL,
		AccessType:    accessType,
	}, nil
}

func normalizeAccessType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "orm":
		return "orm"
	default:
		return "sql"
	}
}
