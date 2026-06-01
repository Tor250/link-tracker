//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/config"
	kafkainfra "link-tracker/internal/infrastructure/kafka"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	kgo "github.com/segmentio/kafka-go"
	tcKafka "github.com/testcontainers/testcontainers-go/modules/kafka"
)

type recordingSender struct {
	mu       sync.Mutex
	messages chan string
}

func newRecordingSender() *recordingSender {
	return &recordingSender{messages: make(chan string, 10)}
}

func (s *recordingSender) SendMessage(chatID int64, text string, _ int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages <- fmt.Sprintf("%d:%s", chatID, text)
	return nil
}

func TestScrapperToKafkaToBot_Integration(t *testing.T) {
	ctx := context.Background()

	kafkaContainer, err := tcKafka.Run(ctx, "docker.io/confluentinc/confluent-local:7.5.0")
	require.NoError(t, err)
	defer func() {
		_ = kafkaContainer.Terminate(ctx)
	}()

	brokers, err := kafkaContainer.Brokers(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, brokers)

	cfg := &config.Config{
		BotTransport:           "kafka",
		KafkaBrokers:           brokers,
		KafkaTopic:             "link-updates",
		KafkaDLQTopic:          "link-updates-dlq",
		KafkaGroupID:           "bot-e2e-group",
		KafkaMessageFormat:     "json",
		KafkaSchemaRegistryURL: "http://localhost:8085",
		KafkaMaxRetries:        2,
		KafkaRetryBackoff:      100 * time.Millisecond,
	}

	require.NoError(t, createTopic(ctx, brokers[0], cfg.KafkaTopic))
	require.NoError(t, createTopic(ctx, brokers[0], cfg.KafkaDLQTopic))

	sender := newRecordingSender()
	consumer, err := kafkainfra.NewConsumer(cfg, sender)
	require.NoError(t, err)
	defer func() { _ = consumer.Close() }()

	consumerCtx, cancelConsumer := context.WithCancel(ctx)
	defer cancelConsumer()
	go func() {
		_ = consumer.Run(consumerCtx)
	}()

	producer, err := kafkainfra.NewProducer(cfg)
	require.NoError(t, err)
	defer func() { _ = producer.Close() }()

	err = producer.Notify(ctx, domain.LinkUpdate{
		ID:          1,
		URL:         "https://github.com/example/repo",
		Description: "Update detected",
		TgChatIDs:   []int64{101},
	})
	require.NoError(t, err)

	select {
	case message := <-sender.messages:
		assert.Equal(t, "101:Обновление: https://github.com/example/repo", message)
	case <-time.After(15 * time.Second):
		t.Fatal("did not receive bot message from Kafka")
	}
}

func createTopic(ctx context.Context, broker, topic string) error {
	dialer := &kgo.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", broker)
	if err != nil {
		return fmt.Errorf("dial broker: %w", err)
	}
	controller, err := conn.Controller()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("get controller: %w", err)
	}
	if err := conn.Close(); err != nil {
		return fmt.Errorf("close broker conn: %w", err)
	}

	controllerAddress := net.JoinHostPort(controller.Host, strconv.Itoa(controller.Port))
	controllerConn, err := dialer.DialContext(ctx, "tcp", controllerAddress)
	if err != nil {
		return fmt.Errorf("dial controller: %w", err)
	}
	defer func() { _ = controllerConn.Close() }()

	err = controllerConn.CreateTopics(kgo.TopicConfig{
		Topic:             topic,
		NumPartitions:     1,
		ReplicationFactor: 1,
	})
	if err != nil && !strings.Contains(err.Error(), "Topic with this name already exists") {
		return fmt.Errorf("create topic %s: %w", topic, err)
	}
	return nil
}
