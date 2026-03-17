package config_test

import (
	"os"
	"testing"

	"link-tracker/internal/infrastructure/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_Success(t *testing.T) {
	os.Setenv("APP_TELEGRAM_TOKEN", "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11")
	os.Setenv("LOG_LEVEL", "debug")
	defer os.Unsetenv("APP_TELEGRAM_TOKEN")
	defer os.Unsetenv("LOG_LEVEL")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11", cfg.TelegramToken)
	assert.Equal(t, "debug", cfg.LogLevel)
}

func TestLoad_MissingToken(t *testing.T) {
	os.Unsetenv("APP_TELEGRAM_TOKEN")
	os.Setenv("LOG_LEVEL", "info")
	defer os.Unsetenv("LOG_LEVEL")
	cfg, err := config.Load()
	assert.Error(t, err)
	assert.Nil(t, cfg)
}

func TestLoad_DefaultLogLevel(t *testing.T) {
	os.Setenv("APP_TELEGRAM_TOKEN", "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11")
	os.Unsetenv("LOG_LEVEL")
	defer os.Unsetenv("APP_TELEGRAM_TOKEN")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "info", cfg.LogLevel)
}
