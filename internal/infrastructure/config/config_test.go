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
	defer os.Unsetenv("APP_TELEGRAM_TOKEN")
	defer os.Unsetenv("LOG_LEVEL")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11", cfg.TelegramToken)
	assert.Equal(t, "debug", cfg.LogLevel)
}

func TestLoad_MissingToken(t *testing.T) {
	t.Setenv("LOG_LEVEL", "info")
	originalToken := os.Getenv("APP_TELEGRAM_TOKEN")
	os.Unsetenv("APP_TELEGRAM_TOKEN")
	defer func() {
		if originalToken != "" {
			os.Setenv("APP_TELEGRAM_TOKEN", originalToken)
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
