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

	KafkaBrokers           []string
	KafkaTopic             string
	KafkaDLQTopic          string
	KafkaGroupID           string
	KafkaMessageFormat     string
	KafkaSchemaRegistryURL string
	KafkaMaxRetries        int
	KafkaRetryBackoff      time.Duration

	OutboxEnabled      bool
	OutboxPollInterval time.Duration
	OutboxBatchSize    int

	ValkeyAddrs   []string
	ValkeyTTL     time.Duration
	ValkeyEnabled bool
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
	defaultKafkaBrokers     = "localhost:9092,localhost:9093,localhost:9094"
	defaultKafkaTopic       = "link-updates"
	defaultKafkaDLQTopic    = "link-updates-dlq"
	defaultKafkaGroupID     = "link-tracker-bot"
	defaultKafkaFormat      = "json"
	defaultSchemaRegistry   = "http://localhost:8085"
	defaultKafkaMaxRetries  = 3
	defaultKafkaBackoff     = 2 * time.Second
	defaultOutboxEnabled    = true
	defaultOutboxPoll       = 2 * time.Second
	defaultOutboxBatchSize  = 100
	defaultValkeyAddrs      = "localhost:6381,localhost:6382,localhost:6383"
	defaultValkeyTTL        = 5 * time.Minute
	defaultValkeyEnabled    = true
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
	kafkaBackoff := normalizeDurationSeconds(os.Getenv("KAFKA_RETRY_BACKOFF_SECONDS"), defaultKafkaBackoff)
	outboxPoll := normalizeDurationSeconds(os.Getenv("OUTBOX_POLL_INTERVAL_SECONDS"), defaultOutboxPoll)
	outboxEnabled := normalizeBool(os.Getenv("OUTBOX_ENABLED"), defaultOutboxEnabled)
	valkeyTTL := normalizeDurationSeconds(os.Getenv("VALKEY_TTL_SECONDS"), defaultValkeyTTL)
	valkeyEnabled := normalizeBool(os.Getenv("VALKEY_ENABLED"), defaultValkeyEnabled)

	return &Config{
		TelegramToken:          token,
		LogLevel:               level,
		GitHubToken:            strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		DatabaseURL:            databaseURL,
		AccessType:             accessType,
		BotHTTPAddr:            envOrDefault("BOT_HTTP_ADDR", defaultBotHTTPAddr),
		BotGRPCAddr:            envOrDefault("BOT_GRPC_ADDR", defaultBotGRPCAddr),
		BotTransport:           normalizeBotTransport(os.Getenv("BOT_TRANSPORT")),
		BotURL:                 envOrDefault("BOT_URL", defaultBotURL),
		ScrapperHTTPAddr:       envOrDefault("SCRAPPER_HTTP_ADDR", defaultScrapperHTTPAddr),
		ScrapperGRPCAddr:       envOrDefault("SCRAPPER_GRPC_ADDR", defaultScrapperGRPCAddr),
		ScrapperTransport:      normalizeTransport(os.Getenv("SCRAPPER_TRANSPORT")),
		ScrapperURL:            envOrDefault("SCRAPPER_URL", defaultScrapperURL),
		GitHubBaseURL:          envOrDefault("GITHUB_API_BASE_URL", defaultGitHubBaseURL),
		StackOverflowBaseURL:   envOrDefault("STACKOVERFLOW_API_BASE_URL", defaultStackOverflowURL),
		CheckInterval:          checkInterval,
		CheckBatchSize:         checkBatchSize,
		CheckWorkers:           checkWorkers,
		KafkaBrokers:           normalizeBrokers(envOrDefault("KAFKA_BROKERS", defaultKafkaBrokers)),
		KafkaTopic:             envOrDefault("KAFKA_TOPIC", defaultKafkaTopic),
		KafkaDLQTopic:          envOrDefault("KAFKA_DLQ_TOPIC", defaultKafkaDLQTopic),
		KafkaGroupID:           envOrDefault("KAFKA_GROUP_ID", defaultKafkaGroupID),
		KafkaMessageFormat:     normalizeMessageFormat(os.Getenv("KAFKA_MESSAGE_FORMAT")),
		KafkaSchemaRegistryURL: envOrDefault("KAFKA_SCHEMA_REGISTRY_URL", defaultSchemaRegistry),
		KafkaMaxRetries:        normalizePositiveInt(os.Getenv("KAFKA_MAX_RETRIES"), defaultKafkaMaxRetries),
		KafkaRetryBackoff:      kafkaBackoff,
		OutboxEnabled:          outboxEnabled,
		OutboxPollInterval:     outboxPoll,
		OutboxBatchSize:        normalizePositiveInt(os.Getenv("OUTBOX_BATCH_SIZE"), defaultOutboxBatchSize),
		ValkeyAddrs:            normalizeBrokers(envOrDefault("VALKEY_ADDRS", defaultValkeyAddrs)),
		ValkeyTTL:              valkeyTTL,
		ValkeyEnabled:          valkeyEnabled,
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

func normalizeBotTransport(raw string) string {
	transport := strings.ToLower(strings.TrimSpace(raw))
	switch transport {
	case "", "kafka":
		return "kafka"
	case "grpc":
		return "grpc"
	default:
		return "http"
	}
}

func normalizeMessageFormat(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "avro":
		return "avro"
	default:
		return "json"
	}
}

func normalizeBrokers(raw string) []string {
	parts := strings.Split(raw, ",")
	brokers := make([]string, 0, len(parts))
	for _, part := range parts {
		broker := strings.TrimSpace(part)
		if broker == "" {
			continue
		}
		brokers = append(brokers, broker)
	}
	if len(brokers) == 0 {
		return []string{"localhost:9092"}
	}
	return brokers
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

func normalizeBool(raw string, fallback bool) bool {
	raw = strings.ToLower(strings.TrimSpace(raw))
	switch raw {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	default:
		return fallback
	}
}
