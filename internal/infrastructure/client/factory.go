package client

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"link-tracker/internal/application/handler"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/config"
	kafkainfra "link-tracker/internal/infrastructure/kafka"
)

const defaultHTTPClientTimeout = 10 * time.Second

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: defaultHTTPClientTimeout}
}

// NewScrapperClient создаёт клиент для общения со Scrapper через выбранный транспорт.
func NewScrapperClient(cfg *config.Config) (handler.ScrapperClient, func() error, error) {
	transport := strings.ToLower(strings.TrimSpace(cfg.ScrapperTransport))
	switch transport {
	case "grpc":
		grpcClient, err := NewScrapperGRPCClient(cfg.ScrapperGRPCAddr)
		if err != nil {
			return nil, nil, fmt.Errorf("initialize scrapper grpc client: %w", err)
		}
		return grpcClient, grpcClient.Close, nil
	default:
		httpClient := NewScrapperHTTPClient(cfg.ScrapperURL, nil)
		return httpClient, func() error { return nil }, nil
	}
}

// NewBotNotifier создаёт отправитель уведомлений в Bot через выбранный транспорт.
func NewBotNotifier(cfg *config.Config) (domain.BotNotifier, func() error, error) {
	transport := strings.ToLower(strings.TrimSpace(cfg.BotTransport))
	switch transport {
	case "kafka":
		producer, err := kafkainfra.NewProducer(cfg)
		if err != nil {
			return nil, nil, fmt.Errorf("initialize kafka producer: %w", err)
		}
		return producer, producer.Close, nil
	case "grpc":
		grpcClient, err := NewBotGRPCClient(cfg.BotGRPCAddr)
		if err != nil {
			return nil, nil, fmt.Errorf("initialize bot grpc client: %w", err)
		}
		return grpcClient, grpcClient.Close, nil
	default:
		resilientHTTP := NewResilientHTTPClient(ResilientHTTPConfig{
			Timeout:        cfg.HTTPTimeout,
			RetryAttempts:  cfg.HTTPRetryAttempts,
			RetryDelay:     cfg.HTTPRetryDelay,
			RetryStrategy:  cfg.HTTPRetryStrategy,
			RetryableCodes: cfg.HTTPRetryableCodes,
			CircuitBreaker: CircuitBreakerConfig{
				Enabled:     cfg.CircuitBreakerEnabled,
				Timeout:     cfg.CircuitBreakerTimeout,
				Interval:    cfg.CircuitBreakerInterval,
				Threshold:   cfg.CircuitBreakerThreshold,
				MinRequests: cfg.CircuitBreakerMinRequests,
			},
		})
		primaryNotifier := NewBotClient(cfg.BotURL, resilientHTTP)

		if !cfg.FallbackEnabled {
			return primaryNotifier, func() error { return nil }, nil
		}

		kafkaProducer, err := kafkainfra.NewProducer(cfg)
		if err != nil {
			return nil, nil, fmt.Errorf("initialize fallback kafka producer: %w", err)
		}

		fallbackNotifier := &fallbackBotNotifier{
			primary:   primaryNotifier,
			secondary: kafkaProducer,
		}
		closeFn := func() error { return kafkaProducer.Close() }
		return fallbackNotifier, closeFn, nil
	}
}

// NewScrapperDataClients создаёт клиентов GitHub и StackOverflow на основе конфигурации.
func NewScrapperDataClients(cfg *config.Config) (domain.GitHubClient, domain.StackOverflowClient) {
	resilientHTTP := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        cfg.HTTPTimeout,
		RetryAttempts:  cfg.HTTPRetryAttempts,
		RetryDelay:     cfg.HTTPRetryDelay,
		RetryStrategy:  cfg.HTTPRetryStrategy,
		RetryableCodes: cfg.HTTPRetryableCodes,
		CircuitBreaker: CircuitBreakerConfig{
			Enabled:     cfg.CircuitBreakerEnabled,
			Timeout:     cfg.CircuitBreakerTimeout,
			Interval:    cfg.CircuitBreakerInterval,
			Threshold:   cfg.CircuitBreakerThreshold,
			MinRequests: cfg.CircuitBreakerMinRequests,
		},
	})

	ghClient := NewGitHubClient(resilientHTTP)
	ghClient.SetBaseURL(cfg.GitHubBaseURL)
	ghClient.SetToken(cfg.GitHubToken)

	soClient := NewStackOverflowClient(resilientHTTP)
	soClient.SetBaseURL(cfg.StackOverflowBaseURL)

	return ghClient, soClient
}

// NewValkeyClientFactory создаёт клиент для Valkey кластера.
func NewValkeyClientFactory(cfg *config.Config) (*ValkeyClient, func() error, error) {
	if !cfg.ValkeyEnabled {
		return nil, func() error { return nil }, nil
	}
	client, err := NewValkeyClient(cfg.ValkeyAddrs, cfg.ValkeyTTL, cfg.ValkeyClientCacheEnabled)
	if err != nil {
		return nil, func() error { return nil }, fmt.Errorf("initialize valkey client: %w", err)
	}
	return client, client.Close, nil
}

type fallbackBotNotifier struct {
	primary   domain.BotNotifier
	secondary domain.BotNotifier
}

func (n *fallbackBotNotifier) Notify(ctx context.Context, update domain.LinkUpdate) error {
	err := n.primary.Notify(ctx, update)
	if err == nil {
		return nil
	}

	slog.Warn("Primary notifier failed, fallback to Kafka",
		slog.String("url", update.URL),
		slog.Any("error", err))

	fallbackErr := n.secondary.Notify(ctx, update)
	if fallbackErr != nil {
		return errors.Join(err, fallbackErr)
	}
	return nil
}
