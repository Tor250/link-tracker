package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/sony/gobreaker"
)

const (
	defaultBreakerTimeout   = 30 * time.Second
	defaultBreakerFailures  = 5
	defaultClientStatusCode = 400
)

type Notification struct {
	ChatID  int64    `json:"chat_id"`
	Message string   `json:"message"`
	Links   []string `json:"links"`
}

type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

type KafkaProducer interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
}

type Notifier struct {
	httpClient      HTTPClient
	kafkaProducer   KafkaProducer
	notifierURL     string
	kafkaTopic      string
	fallbackEnabled bool
	breaker         *gobreaker.CircuitBreaker
}

func NewNotifier(
	httpClient HTTPClient,
	kafkaProducer KafkaProducer,
	notifierURL string,
	kafkaTopic string,
	fallbackEnabled bool,
) *Notifier {
	return &Notifier{
		httpClient:      httpClient,
		kafkaProducer:   kafkaProducer,
		notifierURL:     notifierURL,
		kafkaTopic:      kafkaTopic,
		fallbackEnabled: fallbackEnabled,
		breaker: gobreaker.NewCircuitBreaker(gobreaker.Settings{
			Name:        "notifier",
			Timeout:     defaultBreakerTimeout,
			ReadyToTrip: func(counts gobreaker.Counts) bool { return counts.TotalFailures >= defaultBreakerFailures },
		}),
	}
}

func (n *Notifier) Notify(ctx context.Context, notif Notification) error {
	// Pытаемся отправить через HTTP
	err := n.sendHTTP(ctx, notif)
	if err == nil {
		return nil
	}

	// Если HTTP не удался и включен fallback - используем Kafka
	if n.fallbackEnabled {
		return n.sendKafka(ctx, notif)
	}

	return err
}

func (n *Notifier) sendHTTP(ctx context.Context, notif Notification) error {
	// Проверяем circuit breaker
	if n.breaker != nil {
		_, err := n.breaker.Execute(func() (interface{}, error) {
			return nil, n.doSendHTTP(ctx, notif)
		})
		if err != nil {
			return fmt.Errorf("circuit breaker: %w", err)
		}
		return nil
	}
	return n.doSendHTTP(ctx, notif)
}

func (n *Notifier) doSendHTTP(ctx context.Context, notif Notification) error {
	body, err := json.Marshal(notif)
	if err != nil {
		return fmt.Errorf("marshal notification: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.notifierURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("http request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= defaultClientStatusCode {
		return fmt.Errorf("http status: %d", resp.StatusCode)
	}

	return nil
}

func (n *Notifier) sendKafka(ctx context.Context, notif Notification) error {
	body, err := json.Marshal(notif)
	if err != nil {
		return fmt.Errorf("marshal notification: %w", err)
	}

	msg := kafka.Message{
		Topic: n.kafkaTopic,
		Key:   []byte(fmt.Sprintf("notif-%d", notif.ChatID)),
		Value: body,
		Time:  time.Now(),
	}

	if writeErr := n.kafkaProducer.WriteMessages(ctx, msg); writeErr != nil {
		return fmt.Errorf("kafka write: %w", writeErr)
	}

	return nil
}
