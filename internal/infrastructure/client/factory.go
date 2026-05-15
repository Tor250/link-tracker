package client

import (
	"fmt"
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
		httpClient := NewBotClient(cfg.BotURL, nil)
		return httpClient, func() error { return nil }, nil
	}
}

// NewScrapperDataClients создаёт клиентов GitHub и StackOverflow на основе конфигурации.
func NewScrapperDataClients(cfg *config.Config) (domain.GitHubClient, domain.StackOverflowClient) {
	ghClient := NewGitHubClient(nil)
	ghClient.SetBaseURL(cfg.GitHubBaseURL)
	ghClient.SetToken(cfg.GitHubToken)

	soClient := NewStackOverflowClient(nil)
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
