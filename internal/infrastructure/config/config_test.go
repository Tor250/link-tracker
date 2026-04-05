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
	t.Setenv("DATABASE_URL", "postgres://example:example@localhost:5432/test?sslmode=disable")
	t.Setenv("ACCESS_TYPE", "orm")
	defer os.Unsetenv("APP_TELEGRAM_TOKEN")
	defer os.Unsetenv("LOG_LEVEL")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11", cfg.TelegramToken)
	assert.Equal(t, "debug", cfg.LogLevel)
	assert.Equal(t, "postgres://example:example@localhost:5432/test?sslmode=disable", cfg.DatabaseURL)
	assert.Equal(t, "orm", cfg.AccessType)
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

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("APP_TELEGRAM_TOKEN", "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "info", cfg.LogLevel)
	assert.Equal(t, "postgres://postgres:postgres@localhost:5432/link_tracker?sslmode=disable", cfg.DatabaseURL)
	assert.Equal(t, "sql", cfg.AccessType)
	assert.Equal(t, 100, cfg.CheckBatchSize)
	assert.Equal(t, 4, cfg.CheckWorkers)
}

func TestLoadScrapper_WithoutToken(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example:example@localhost:5432/test?sslmode=disable")
	cfg, err := config.LoadScrapper()
	require.NoError(t, err)
	assert.Empty(t, cfg.TelegramToken)
	assert.Equal(t, "postgres://example:example@localhost:5432/test?sslmode=disable", cfg.DatabaseURL)
}

func TestLoadScrapper_BatchSizeNormalization(t *testing.T) {
	t.Setenv("SCRAPPER_BATCH_SIZE", "10")
	t.Setenv("SCRAPPER_WORKERS", "0")
	cfg, err := config.LoadScrapper()
	require.NoError(t, err)
	assert.Equal(t, 50, cfg.CheckBatchSize)
	assert.Equal(t, 4, cfg.CheckWorkers)

	t.Setenv("SCRAPPER_BATCH_SIZE", "900")
	cfg, err = config.LoadScrapper()
	require.NoError(t, err)
	assert.Equal(t, 500, cfg.CheckBatchSize)
}
