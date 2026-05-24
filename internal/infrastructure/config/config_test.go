package config_test

import (
	"os"
	"testing"
	"time"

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
	assert.Equal(t, "kafka", cfg.BotTransport)
	assert.Equal(t, "json", cfg.KafkaMessageFormat)
	assert.Equal(t, "link-updates", cfg.KafkaTopic)
	assert.Equal(t, "link-updates-dlq", cfg.KafkaDLQTopic)
	assert.Equal(t, "link-tracker-bot", cfg.KafkaGroupID)
	assert.Equal(t, "http://localhost:8085", cfg.KafkaSchemaRegistryURL)
	assert.Equal(t, 3, cfg.KafkaMaxRetries)
	assert.Equal(t, "link.raw-updates", cfg.AIKafkaInputTopic)
	assert.Equal(t, "link.processed-updates", cfg.AIKafkaOutputTopic)
	assert.Equal(t, "link-tracker-agent", cfg.AIKafkaGroupID)
	assert.Equal(t, []string{"spam", "ads", "promo"}, cfg.AIStopWords)
	assert.Equal(t, []string{"bot-user"}, cfg.AIExcludedAuthors)
	assert.Equal(t, 20, cfg.AIMinLength)
	assert.Equal(t, 500, cfg.AISummaryThreshold)
	assert.Equal(t, "stub", cfg.AISummarizerMode)
	assert.Equal(t, []string{"critical", "urgent", "breaking", "security"}, cfg.AIPriorityHighWords)
	assert.Equal(t, []string{"minor", "typo", "chore", "docs"}, cfg.AIPriorityLowWords)
	assert.Equal(t, 30*time.Second, cfg.AIGroupWindow)
	assert.True(t, cfg.OutboxEnabled)
	assert.Equal(t, 100, cfg.CheckBatchSize)
	assert.Equal(t, 4, cfg.CheckWorkers)
	assert.True(t, cfg.ValkeyClientCacheEnabled)
}

func TestLoadScrapper_WithoutToken(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example:example@localhost:5432/test?sslmode=disable")
	cfg, err := config.LoadScrapper()
	require.NoError(t, err)
	assert.Empty(t, cfg.TelegramToken)
	assert.Equal(t, "postgres://example:example@localhost:5432/test?sslmode=disable", cfg.DatabaseURL)
}

func TestLoadAgent_WithoutToken(t *testing.T) {
	cfg, err := config.LoadAgent()
	require.NoError(t, err)
	assert.Empty(t, cfg.TelegramToken)
	assert.Equal(t, "stub", cfg.AISummarizerMode)
}

func TestLoadScrapper_BatchSizeNormalization(t *testing.T) {
	t.Setenv("SCRAPPER_BATCH_SIZE", "10")
	t.Setenv("SCRAPPER_WORKERS", "0")
	cfg, err := config.LoadScrapper()
	require.NoError(t, err)
	assert.Equal(t, 50, cfg.CheckBatchSize)
	assert.Equal(t, 4, cfg.CheckWorkers)
	assert.Equal(t, "kafka", cfg.BotTransport)

	t.Setenv("SCRAPPER_BATCH_SIZE", "900")
	cfg, err = config.LoadScrapper()
	require.NoError(t, err)
	assert.Equal(t, 500, cfg.CheckBatchSize)
}

func TestLoad_KafkaOverrides(t *testing.T) {
	t.Setenv("APP_TELEGRAM_TOKEN", "token")
	t.Setenv("BOT_TRANSPORT", "grpc")
	t.Setenv("KAFKA_BROKERS", "kafka-1:9092, kafka-2:9092")
	t.Setenv("KAFKA_MESSAGE_FORMAT", "avro")
	t.Setenv("KAFKA_MAX_RETRIES", "7")
	t.Setenv("OUTBOX_ENABLED", "false")
	t.Setenv("VALKEY_CLIENT_CACHE_ENABLED", "false")

	cfg, err := config.Load()
	require.NoError(t, err)

	assert.Equal(t, "grpc", cfg.BotTransport)
	assert.Equal(t, []string{"kafka-1:9092", "kafka-2:9092"}, cfg.KafkaBrokers)
	assert.Equal(t, "avro", cfg.KafkaMessageFormat)
	assert.Equal(t, 7, cfg.KafkaMaxRetries)
	assert.False(t, cfg.OutboxEnabled)
	assert.False(t, cfg.ValkeyClientCacheEnabled)
}

func TestLoad_AIPriorityAndGroupingOverrides(t *testing.T) {
	t.Setenv("AI_PRIORITY_HIGH_KEYWORDS", "p1,blocker")
	t.Setenv("AI_PRIORITY_LOW_KEYWORDS", "minor,docs")
	t.Setenv("AI_GROUPING_WINDOW_MS", "1200")

	cfg, err := config.LoadScrapper()
	require.NoError(t, err)

	assert.Equal(t, []string{"p1", "blocker"}, cfg.AIPriorityHighWords)
	assert.Equal(t, []string{"minor", "docs"}, cfg.AIPriorityLowWords)
	assert.Equal(t, 1200*time.Millisecond, cfg.AIGroupWindow)
}

func TestLoad_ResilienceOverrides(t *testing.T) {
	t.Setenv("APP_TELEGRAM_TOKEN", "token")
	t.Setenv("HTTP_TIMEOUT_SECONDS", "7")
	t.Setenv("HTTP_RETRY_ATTEMPTS", "4")
	t.Setenv("HTTP_RETRY_DELAY_SECONDS", "2")
	t.Setenv("HTTP_RETRY_STRATEGY", "exponential")
	t.Setenv("HTTP_RETRYABLE_CODES", "500,504")
	t.Setenv("CIRCUIT_BREAKER_THRESHOLD", "0.75")
	t.Setenv("RATE_LIMIT_RATE", "25")
	t.Setenv("RATE_LIMIT_BURST", "40")

	cfg, err := config.Load()
	require.NoError(t, err)

	assert.Equal(t, 7*time.Second, cfg.HTTPTimeout)
	assert.Equal(t, uint(4), cfg.HTTPRetryAttempts)
	assert.Equal(t, 2*time.Second, cfg.HTTPRetryDelay)
	assert.Equal(t, "exponential", cfg.HTTPRetryStrategy)
	assert.Equal(t, []uint32{500, 504}, cfg.HTTPRetryableCodes)
	assert.InDelta(t, 0.75, cfg.CircuitBreakerThreshold, 0.000001)
	assert.InDelta(t, 25.0, cfg.RateLimitRate, 0.000001)
	assert.Equal(t, 40, cfg.RateLimitBurst)
}

func TestLoad_ResilienceRetryStrategyFallback(t *testing.T) {
	t.Setenv("APP_TELEGRAM_TOKEN", "token")
	t.Setenv("HTTP_RETRY_STRATEGY", "invalid")

	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "constant", cfg.HTTPRetryStrategy)
}
