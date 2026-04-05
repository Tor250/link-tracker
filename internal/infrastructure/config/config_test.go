package config_test

import (
	"os"
	"testing"

	"link-tracker/internal/infrastructure/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_Success(t *testing.T) {
	t.Setenv("APP_TELEGRAM_TOKEN", "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("GITHUB_TOKEN", "gh-token")
	t.Setenv("BOT_HTTP_ADDR", ":8181")
	t.Setenv("BOT_GRPC_ADDR", ":9191")
	t.Setenv("BOT_TRANSPORT", "grpc")
	t.Setenv("BOT_URL", "http://bot:8181")
	t.Setenv("SCRAPPER_HTTP_ADDR", ":8282")
	t.Setenv("SCRAPPER_GRPC_ADDR", ":9292")
	t.Setenv("SCRAPPER_TRANSPORT", "http")
	t.Setenv("SCRAPPER_URL", "http://scrapper:8282")
	t.Setenv("GITHUB_API_BASE_URL", "https://github.example.com")
	t.Setenv("STACKOVERFLOW_API_BASE_URL", "https://so.example.com")
	defer os.Unsetenv("APP_TELEGRAM_TOKEN")
	defer os.Unsetenv("LOG_LEVEL")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11", cfg.TelegramToken)
	assert.Equal(t, "debug", cfg.LogLevel)
	assert.Equal(t, "gh-token", cfg.GitHubToken)
	assert.Equal(t, ":8181", cfg.BotHTTPAddr)
	assert.Equal(t, ":9191", cfg.BotGRPCAddr)
	assert.Equal(t, "grpc", cfg.BotTransport)
	assert.Equal(t, "http://bot:8181", cfg.BotURL)
	assert.Equal(t, ":8282", cfg.ScrapperHTTPAddr)
	assert.Equal(t, ":9292", cfg.ScrapperGRPCAddr)
	assert.Equal(t, "http", cfg.ScrapperTransport)
	assert.Equal(t, "http://scrapper:8282", cfg.ScrapperURL)
	assert.Equal(t, "https://github.example.com", cfg.GitHubBaseURL)
	assert.Equal(t, "https://so.example.com", cfg.StackOverflowBaseURL)
}

func TestLoad_MissingToken(t *testing.T) {
	t.Setenv("LOG_LEVEL", "info")
	originalToken := os.Getenv("APP_TELEGRAM_TOKEN")
	os.Unsetenv("APP_TELEGRAM_TOKEN")
	defer func() {
		if originalToken != "" {
			t.Setenv("APP_TELEGRAM_TOKEN", originalToken)
		}
	}()
	cfg, err := config.Load()
	require.Error(t, err)
	assert.Nil(t, cfg)
}

func TestLoad_DefaultLogLevel(t *testing.T) {
	t.Setenv("APP_TELEGRAM_TOKEN", "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "info", cfg.LogLevel)
}

func TestLoadScrapper_DoesNotRequireTelegramToken(t *testing.T) {
	originalToken := os.Getenv("APP_TELEGRAM_TOKEN")
	os.Unsetenv("APP_TELEGRAM_TOKEN")
	defer func() {
		if originalToken != "" {
			t.Setenv("APP_TELEGRAM_TOKEN", originalToken)
		}
	}()
	cfg, err := config.LoadScrapper()
	require.NoError(t, err)
	assert.Empty(t, cfg.TelegramToken)
	assert.Equal(t, "info", cfg.LogLevel)
}
