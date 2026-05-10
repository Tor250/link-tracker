package notifier

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockKafkaProducer struct {
	messages []kafka.Message
	err      error
}

func (m *mockKafkaProducer) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	if m.err != nil {
		return m.err
	}
	m.messages = append(m.messages, msgs...)
	return nil
}

func TestNotifier_HTTPSuccess(t *testing.T) {
	var received bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		received = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// Используем реальный HTTP клиент вместо мока
	httpClient := &http.Client{}
	mockKafka := &mockKafkaProducer{}

	notifier := NewNotifier(httpClient, mockKafka, server.URL, "test-topic", true)

	err := notifier.Notify(context.Background(), Notification{
		ChatID:  123,
		Message: "test",
	})

	require.NoError(t, err)
	assert.True(t, received)
	assert.Empty(t, mockKafka.messages) // Kafka не должен использоваться
}

func TestNotifier_FallbackToKafka(t *testing.T) {
	// Сервер всегда возвращает ошибку
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	httpClient := &http.Client{}
	mockKafka := &mockKafkaProducer{}

	notifier := NewNotifier(httpClient, mockKafka, server.URL, "test-topic", true)

	err := notifier.Notify(context.Background(), Notification{
		ChatID:  123,
		Message: "test",
	})

	require.NoError(t, err)
	assert.Len(t, mockKafka.messages, 1)
}

func TestNotifier_FallbackDisabled(t *testing.T) {
	httpClient := &http.Client{}
	mockKafka := &mockKafkaProducer{}

	// Неверный URL - запрос не пройдёт
	notifier := NewNotifier(httpClient, mockKafka, "http://127.0.0.1:1", "test-topic", false)

	err := notifier.Notify(context.Background(), Notification{
		ChatID:  123,
		Message: "test",
	})

	require.Error(t, err)
	assert.Empty(t, mockKafka.messages) // Kafka не должен использоваться
}

func TestNotifier_CircuitBreakerOpens(t *testing.T) {
	// Сервер всегда возвращает ошибку
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	httpClient := &http.Client{}
	mockKafka := &mockKafkaProducer{}

	notifier := NewNotifier(httpClient, mockKafka, server.URL, "test-topic", true)

	// Несколько неудачных запросов должны открыть circuit breaker
	for range 10 {
		_ = notifier.Notify(context.Background(), Notification{ChatID: 123})
	}

	// После открытия circuit breaker, Kafka должна использоваться сразу
	mockKafka.messages = nil
	err := notifier.Notify(context.Background(), Notification{ChatID: 999})
	require.NoError(t, err)
	assert.Len(t, mockKafka.messages, 1)
}

func TestNotifier_FallbackOnHTTPError(t *testing.T) {
	httpClient := &http.Client{}
	mockKafka := &mockKafkaProducer{}

	// Неверный URL - запрос не пройдёт
	notifier := NewNotifier(httpClient, mockKafka, "http://127.0.0.1:1", "test-topic", true)

	err := notifier.Notify(context.Background(), Notification{
		ChatID:  123,
		Message: "test",
	})

	require.NoError(t, err) // Fallback на Kafka успешен
	assert.Len(t, mockKafka.messages, 1)
}
