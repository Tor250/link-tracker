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
}

// Load загружает конфигурацию из переменных окружения
func Load() (*Config, error) {
	token := strings.TrimSpace(os.Getenv("APP_TELEGRAM_TOKEN"))
	if token == "" {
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

	return &Config{
		TelegramToken: token,
		LogLevel:      level,
	}, nil
}
