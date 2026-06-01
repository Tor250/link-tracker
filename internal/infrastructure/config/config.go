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
	BotMetricsAddr       string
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
	AIKafkaInputTopic      string
	AIKafkaOutputTopic     string
	AIKafkaGroupID         string

	AIStopWords       []string
	AIExcludedAuthors []string
	AIMinLength       int

	AISummaryThreshold  int
	AISummarizerMode    string
	AISummarizerURL     string
	AISummarizerToken   string
	AISummarizerTimeout time.Duration
	AIPriorityHighWords []string
	AIPriorityLowWords  []string
	AIGroupWindow       time.Duration

	OutboxEnabled      bool
	OutboxPollInterval time.Duration
	OutboxBatchSize    int

	ValkeyAddrs              []string
	ValkeyTTL                time.Duration
	ValkeyEnabled            bool
	ValkeyClientCacheEnabled bool
	MetricsPushGatewayURL    string
	MetricsPushInterval      time.Duration

	// Resilience patterns configuration
	HTTPTimeout        time.Duration
	HTTPRetryAttempts  uint
	HTTPRetryDelay     time.Duration
	HTTPRetryStrategy  string
	HTTPRetryableCodes []uint32

	CircuitBreakerEnabled     bool
	CircuitBreakerTimeout     time.Duration
	CircuitBreakerInterval    time.Duration
	CircuitBreakerThreshold   float64
	CircuitBreakerMinRequests uint32

	RateLimitEnabled bool
	RateLimitRate    float64
	RateLimitBurst   int

	FallbackEnabled bool
}

const (
	defaultLogLevel                 = "info"
	defaultDatabaseURL              = "postgres://postgres:postgres@localhost:5432/link_tracker?sslmode=disable"
	defaultBotHTTPAddr              = ":8081"
	defaultBotGRPCAddr              = ":8091"
	defaultBotMetricsAddr           = ":8011"
	defaultBotURL                   = "http://localhost:8081"
	defaultScrapperHTTPAddr         = ":8080"
	defaultScrapperGRPCAddr         = ":8090"
	defaultScrapperURL              = "http://localhost:8080"
	defaultGitHubBaseURL            = "https://api.github.com"
	defaultStackOverflowURL         = "https://api.stackexchange.com/2.3"
	defaultCheckInterval            = time.Minute
	defaultCheckBatchSize           = 100
	defaultCheckWorkers             = 4
	minCheckBatchSize               = 50
	maxCheckBatchSize               = 500
	defaultKafkaBrokers             = "localhost:9092,localhost:9093,localhost:9094"
	defaultKafkaTopic               = "link-updates"
	defaultKafkaDLQTopic            = "link-updates-dlq"
	defaultKafkaGroupID             = "link-tracker-bot"
	defaultKafkaFormat              = "json"
	defaultSchemaRegistry           = "http://localhost:8085"
	defaultKafkaMaxRetries          = 3
	defaultKafkaBackoff             = 2 * time.Second
	defaultAIKafkaInputTopic        = "link.raw-updates"
	defaultAIKafkaOutputTopic       = "link.processed-updates"
	defaultAIKafkaGroupID           = "link-tracker-agent"
	defaultAIStopWords              = "spam,ads,promo"
	defaultAIExcludedAuthors        = "bot-user"
	defaultAIMinLength              = 20
	defaultAISummaryThreshold       = 500
	defaultAISummarizerMode         = "stub"
	defaultAISummarizerTimeout      = 10 * time.Second
	defaultAIPriorityHighWords      = "critical,urgent,breaking,security"
	defaultAIPriorityLowWords       = "minor,typo,chore,docs"
	defaultAIGroupWindow            = 30 * time.Second
	defaultOutboxEnabled            = true
	defaultOutboxPoll               = 2 * time.Second
	defaultOutboxBatchSize          = 100
	defaultValkeyAddrs              = "localhost:6381,localhost:6382,localhost:6383"
	defaultValkeyTTL                = 5 * time.Minute
	defaultValkeyEnabled            = true
	defaultValkeyClientCacheEnabled = true
	defaultMetricsPushGatewayURL    = ""
	defaultMetricsPushInterval      = 15 * time.Second

	// Resilience defaults
	defaultHTTPTimeout        = 10 * time.Second
	defaultHTTPRetryAttempts  = uint(3)
	defaultHTTPRetryDelay     = 1 * time.Second
	defaultHTTPRetryStrategy  = "constant"
	defaultHTTPRetryableCodes = "500,502,503,504"

	defaultCircuitBreakerEnabled     = true
	defaultCircuitBreakerTimeout     = 30 * time.Second
	defaultCircuitBreakerInterval    = 30 * time.Second
	defaultCircuitBreakerThreshold   = 0.5
	defaultCircuitBreakerMinRequests = uint32(10)

	defaultRateLimitEnabled = true
	defaultRateLimitRate    = 10.0
	defaultRateLimitBurst   = 20

	defaultFallbackEnabled = true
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

// LoadAgent загружает конфигурацию для AI Agent без требования Telegram-токена.
func LoadAgent() (*Config, error) {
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
	aiSummarizerTimeout := normalizeDurationSeconds(os.Getenv("AI_SUMMARIZER_TIMEOUT_SECONDS"), defaultAISummarizerTimeout)
	aiGroupWindow := normalizeDurationMilliseconds(os.Getenv("AI_GROUPING_WINDOW_MS"), defaultAIGroupWindow)
	outboxPoll := normalizeDurationSeconds(os.Getenv("OUTBOX_POLL_INTERVAL_SECONDS"), defaultOutboxPoll)
	outboxEnabled := normalizeBool(os.Getenv("OUTBOX_ENABLED"), defaultOutboxEnabled)
	valkeyTTL := normalizeDurationSeconds(os.Getenv("VALKEY_TTL_SECONDS"), defaultValkeyTTL)
	valkeyEnabled := normalizeBool(os.Getenv("VALKEY_ENABLED"), defaultValkeyEnabled)
	valkeyClientCacheEnabled := normalizeBool(
		os.Getenv("VALKEY_CLIENT_CACHE_ENABLED"),
		defaultValkeyClientCacheEnabled,
	)
	metricsPushGatewayURL, metricsPushInterval := loadMetricsConfig()

	httpTimeout := normalizeDurationSeconds(os.Getenv("HTTP_TIMEOUT_SECONDS"), defaultHTTPTimeout)
	httpRetryAttempts := normalizePositiveInt(os.Getenv("HTTP_RETRY_ATTEMPTS"), int(defaultHTTPRetryAttempts))
	httpRetryDelay := normalizeDurationSeconds(os.Getenv("HTTP_RETRY_DELAY_SECONDS"), defaultHTTPRetryDelay)
	httpRetryStrategy := normalizeRetryStrategy(os.Getenv("HTTP_RETRY_STRATEGY"), defaultHTTPRetryStrategy)
	httpRetryableCodes := normalizeRetryableCodes(os.Getenv("HTTP_RETRYABLE_CODES"), defaultHTTPRetryableCodes)

	cbEnabled := normalizeBool(os.Getenv("CIRCUIT_BREAKER_ENABLED"), defaultCircuitBreakerEnabled)
	cbTimeout := normalizeDurationSeconds(os.Getenv("CIRCUIT_BREAKER_TIMEOUT_SECONDS"), defaultCircuitBreakerTimeout)
	cbInterval := normalizeDurationSeconds(os.Getenv("CIRCUIT_BREAKER_INTERVAL_SECONDS"), defaultCircuitBreakerInterval)
	cbThreshold := normalizeRatio(os.Getenv("CIRCUIT_BREAKER_THRESHOLD"), defaultCircuitBreakerThreshold)
	cbMinReqs := normalizePositiveInt(os.Getenv("CIRCUIT_BREAKER_MIN_REQUESTS"), int(defaultCircuitBreakerMinRequests))

	rlEnabled := normalizeBool(os.Getenv("RATE_LIMIT_ENABLED"), defaultRateLimitEnabled)
	rlRate := normalizePositiveFloat(os.Getenv("RATE_LIMIT_RATE"), defaultRateLimitRate)
	rlBurst := normalizePositiveInt(os.Getenv("RATE_LIMIT_BURST"), defaultRateLimitBurst)

	fallbackEnabled := normalizeBool(os.Getenv("FALLBACK_ENABLED"), defaultFallbackEnabled)

	return &Config{
		TelegramToken:            token,
		LogLevel:                 level,
		GitHubToken:              strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		DatabaseURL:              databaseURL,
		AccessType:               accessType,
		BotHTTPAddr:              envOrDefault("BOT_HTTP_ADDR", defaultBotHTTPAddr),
		BotGRPCAddr:              envOrDefault("BOT_GRPC_ADDR", defaultBotGRPCAddr),
		BotMetricsAddr:           envOrDefault("BOT_METRICS_ADDR", defaultBotMetricsAddr),
		BotTransport:             normalizeBotTransport(os.Getenv("BOT_TRANSPORT")),
		BotURL:                   envOrDefault("BOT_URL", defaultBotURL),
		ScrapperHTTPAddr:         envOrDefault("SCRAPPER_HTTP_ADDR", defaultScrapperHTTPAddr),
		ScrapperGRPCAddr:         envOrDefault("SCRAPPER_GRPC_ADDR", defaultScrapperGRPCAddr),
		ScrapperTransport:        normalizeTransport(os.Getenv("SCRAPPER_TRANSPORT")),
		ScrapperURL:              envOrDefault("SCRAPPER_URL", defaultScrapperURL),
		GitHubBaseURL:            envOrDefault("GITHUB_API_BASE_URL", defaultGitHubBaseURL),
		StackOverflowBaseURL:     envOrDefault("STACKOVERFLOW_API_BASE_URL", defaultStackOverflowURL),
		CheckInterval:            checkInterval,
		CheckBatchSize:           checkBatchSize,
		CheckWorkers:             checkWorkers,
		KafkaBrokers:             normalizeBrokers(envOrDefault("KAFKA_BROKERS", defaultKafkaBrokers)),
		KafkaTopic:               envOrDefault("KAFKA_TOPIC", defaultKafkaTopic),
		KafkaDLQTopic:            envOrDefault("KAFKA_DLQ_TOPIC", defaultKafkaDLQTopic),
		KafkaGroupID:             envOrDefault("KAFKA_GROUP_ID", defaultKafkaGroupID),
		KafkaMessageFormat:       normalizeMessageFormat(os.Getenv("KAFKA_MESSAGE_FORMAT")),
		KafkaSchemaRegistryURL:   envOrDefault("KAFKA_SCHEMA_REGISTRY_URL", defaultSchemaRegistry),
		KafkaMaxRetries:          normalizePositiveInt(os.Getenv("KAFKA_MAX_RETRIES"), defaultKafkaMaxRetries),
		KafkaRetryBackoff:        kafkaBackoff,
		AIKafkaInputTopic:        envOrDefault("AI_KAFKA_INPUT_TOPIC", defaultAIKafkaInputTopic),
		AIKafkaOutputTopic:       envOrDefault("AI_KAFKA_OUTPUT_TOPIC", defaultAIKafkaOutputTopic),
		AIKafkaGroupID:           envOrDefault("AI_KAFKA_GROUP_ID", defaultAIKafkaGroupID),
		AIStopWords:              normalizeCSV(envOrDefault("AI_FILTER_STOP_WORDS", defaultAIStopWords)),
		AIExcludedAuthors:        normalizeCSV(envOrDefault("AI_FILTER_EXCLUDED_AUTHORS", defaultAIExcludedAuthors)),
		AIMinLength:              normalizePositiveInt(os.Getenv("AI_FILTER_MIN_LENGTH"), defaultAIMinLength),
		AISummaryThreshold:       normalizePositiveInt(os.Getenv("AI_SUMMARY_THRESHOLD"), defaultAISummaryThreshold),
		AISummarizerMode:         normalizeAISummarizerMode(os.Getenv("AI_SUMMARIZER_MODE")),
		AISummarizerURL:          strings.TrimSpace(os.Getenv("AI_SUMMARIZER_URL")),
		AISummarizerToken:        strings.TrimSpace(os.Getenv("AI_SUMMARIZER_TOKEN")),
		AISummarizerTimeout:      aiSummarizerTimeout,
		AIPriorityHighWords:      normalizeCSV(envOrDefault("AI_PRIORITY_HIGH_KEYWORDS", defaultAIPriorityHighWords)),
		AIPriorityLowWords:       normalizeCSV(envOrDefault("AI_PRIORITY_LOW_KEYWORDS", defaultAIPriorityLowWords)),
		AIGroupWindow:            aiGroupWindow,
		OutboxEnabled:            outboxEnabled,
		OutboxPollInterval:       outboxPoll,
		OutboxBatchSize:          normalizePositiveInt(os.Getenv("OUTBOX_BATCH_SIZE"), defaultOutboxBatchSize),
		ValkeyAddrs:              normalizeBrokers(envOrDefault("VALKEY_ADDRS", defaultValkeyAddrs)),
		ValkeyTTL:                valkeyTTL,
		ValkeyEnabled:            valkeyEnabled,
		ValkeyClientCacheEnabled: valkeyClientCacheEnabled,
		MetricsPushGatewayURL:    metricsPushGatewayURL,
		MetricsPushInterval:      metricsPushInterval,

		HTTPTimeout:        httpTimeout,
		HTTPRetryAttempts:  uint(httpRetryAttempts),
		HTTPRetryDelay:     httpRetryDelay,
		HTTPRetryStrategy:  httpRetryStrategy,
		HTTPRetryableCodes: httpRetryableCodes,

		CircuitBreakerEnabled:     cbEnabled,
		CircuitBreakerTimeout:     cbTimeout,
		CircuitBreakerInterval:    cbInterval,
		CircuitBreakerThreshold:   cbThreshold,
		CircuitBreakerMinRequests: uint32(cbMinReqs),

		RateLimitEnabled: rlEnabled,
		RateLimitRate:    rlRate,
		RateLimitBurst:   rlBurst,

		FallbackEnabled: fallbackEnabled,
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

func loadMetricsConfig() (string, time.Duration) {
	metricsPushGatewayURL := envOrDefault("METRICS_PUSHGATEWAY_URL", defaultMetricsPushGatewayURL)
	metricsPushInterval := normalizeDurationSeconds(os.Getenv("METRICS_PUSH_INTERVAL_SECONDS"), defaultMetricsPushInterval)
	return metricsPushGatewayURL, metricsPushInterval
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

func normalizeAISummarizerMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "api":
		return "api"
	default:
		return defaultAISummarizerMode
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

func normalizeCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		values = append(values, value)
	}
	return values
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

func normalizeDurationMilliseconds(raw string, fallback time.Duration) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}

	var parsed int
	if _, err := fmt.Sscan(raw, &parsed); err != nil || parsed <= 0 {
		return fallback
	}
	return time.Duration(parsed) * time.Millisecond
}

func normalizeRetryableCodes(raw string, fallback string) []uint32 {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	parts := strings.Split(s, ",")
	codes := make([]uint32, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		var code uint32
		if _, err := fmt.Sscan(p, &code); err == nil {
			codes = append(codes, code)
		}
	}
	if len(codes) == 0 {
		return []uint32{500, 502, 503, 504}
	}
	return codes
}

func normalizeRetryStrategy(raw string, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "exponential":
		return "exponential"
	case "constant", "":
		return "constant"
	default:
		return fallback
	}
}

func normalizeRatio(raw string, fallback float64) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	var parsed float64
	if _, err := fmt.Sscan(raw, &parsed); err != nil || parsed <= 0 || parsed > 1 {
		return fallback
	}
	return parsed
}

func normalizePositiveFloat(raw string, fallback float64) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	var parsed float64
	if _, err := fmt.Sscan(raw, &parsed); err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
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
