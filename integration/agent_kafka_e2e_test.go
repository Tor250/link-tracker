//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"link-tracker/internal/application/agent"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/config"
	kafkainfra "link-tracker/internal/infrastructure/kafka"

	kgo "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcKafka "github.com/testcontainers/testcontainers-go/modules/kafka"
)

func TestAIAgentPipeline_KafkaIntegration(t *testing.T) {
	ctx := context.Background()

	kafkaContainer, err := tcKafka.Run(ctx, kafkaImage())
	require.NoError(t, err)
	defer func() {
		_ = kafkaContainer.Terminate(ctx)
	}()

	brokers, err := kafkaContainer.Brokers(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, brokers)

	rawTopic := "link.raw-updates"
	processedTopic := "link.processed-updates"
	dlqTopic := "link-updates-dlq"

	require.NoError(t, createTopic(ctx, brokers[0], rawTopic))
	require.NoError(t, createTopic(ctx, brokers[0], processedTopic))
	require.NoError(t, createTopic(ctx, brokers[0], dlqTopic))

	botCfg := &config.Config{
		BotTransport:       "kafka",
		KafkaBrokers:       brokers,
		KafkaTopic:         processedTopic,
		KafkaDLQTopic:      dlqTopic,
		KafkaGroupID:       "bot-agent-e2e-group",
		KafkaMessageFormat: "json",
		KafkaMaxRetries:    1,
		KafkaRetryBackoff:  100 * time.Millisecond,
	}
	agentCfg := &config.Config{
		KafkaBrokers:       brokers,
		KafkaMessageFormat: "json",
		AIKafkaInputTopic:  rawTopic,
		AIKafkaOutputTopic: processedTopic,
		AIKafkaGroupID:     "agent-e2e-group",
		AIGroupWindow:      2 * time.Second,
	}

	processor := agent.NewProcessor(
		agent.FilterConfig{
			StopWords:       []string{"spam"},
			ExcludedAuthors: []string{"bot-user"},
			MinLength:       5,
		},
		agent.SummarizationConfig{Threshold: 40},
		agent.PrioritizationConfig{
			HighKeywords: []string{"critical", "urgent"},
			LowKeywords:  []string{"minor", "docs"},
		},
		&agent.StubSummarizer{},
	)

	agentPipeline, err := kafkainfra.NewAgentPipeline(agentCfg, processor)
	require.NoError(t, err)
	defer func() { _ = agentPipeline.Close() }()

	sender := newRecordingSender()
	botConsumer, err := kafkainfra.NewConsumer(botCfg, sender)
	require.NoError(t, err)
	defer func() { _ = botConsumer.Close() }()

	agentCtx, cancelAgent := context.WithCancel(ctx)
	defer cancelAgent()
	go func() {
		_ = agentPipeline.Run(agentCtx)
	}()

	botCtx, cancelBot := context.WithCancel(ctx)
	defer cancelBot()
	go func() {
		_ = botConsumer.Run(botCtx)
	}()

	rawProducerCfg := &config.Config{
		KafkaBrokers:       brokers,
		KafkaTopic:         rawTopic,
		KafkaMessageFormat: "json",
	}
	rawProducer, err := kafkainfra.NewProducer(rawProducerCfg)
	require.NoError(t, err)
	defer func() { _ = rawProducer.Close() }()

	t.Run("TC-1.1 valid message is processed", func(t *testing.T) {
		err = rawProducer.Notify(ctx, domainUpdate(101, "alice", "critical update message that should be summarized by agent pipeline."))
		require.NoError(t, err)

		select {
		case msg := <-sender.messages:
			assert.Contains(t, msg, "101:Обновление: [HIGH]")
			assert.Contains(t, msg, "...")
		case <-time.After(20 * time.Second):
			t.Fatal("did not receive processed message from agent pipeline")
		}
	})

	t.Run("TC-2.1 updates are grouped by chat within window", func(t *testing.T) {
		err = rawProducer.Notify(ctx, domainUpdate(404, "alice", "minor docs note"))
		require.NoError(t, err)
		err = rawProducer.Notify(ctx, domainUpdate(404, "alice", "urgent security patch"))
		require.NoError(t, err)

		select {
		case msg := <-sender.messages:
			assert.Contains(t, msg, "404:Обновление: [HIGH]")
			assert.Contains(t, msg, "1. minor docs note")
			assert.Contains(t, msg, "2. urgent security patch")
		case <-time.After(20 * time.Second):
			t.Fatal("did not receive grouped message from agent pipeline")
		}

		select {
		case msg := <-sender.messages:
			t.Fatalf("unexpected extra grouped message: %s", msg)
		case <-time.After(3 * time.Second):
		}
	})

	t.Run("TC-3.2 filtered message is not published", func(t *testing.T) {
		err = rawProducer.Notify(ctx, domainUpdate(303, "alice", "spam promo content"))
		require.NoError(t, err)

		select {
		case msg := <-sender.messages:
			t.Fatalf("unexpected message for filtered update: %s", msg)
		case <-time.After(2 * time.Second):
		}
	})

	t.Run("TC-1.2 malformed message does not crash pipeline", func(t *testing.T) {
		writer := &kgo.Writer{
			Addr:                   kgo.TCP(brokers...),
			Topic:                  rawTopic,
			AllowAutoTopicCreation: true,
		}
		defer func() { _ = writer.Close() }()

		err = writer.WriteMessages(ctx, kgo.Message{Key: []byte("bad"), Value: []byte("{broken-json")})
		require.NoError(t, err)

		err = rawProducer.Notify(ctx, domainUpdate(202, "alice", "Second valid update after malformed payload."))
		require.NoError(t, err)

		select {
		case msg := <-sender.messages:
			assert.Contains(t, msg, "202:Обновление:")
		case <-time.After(20 * time.Second):
			t.Fatal("agent pipeline stopped after malformed message")
		}
	})
}

func domainUpdate(chatID int64, author, description string) domain.LinkUpdate {
	return domain.LinkUpdate{
		ID:          chatID,
		Description: description,
		Author:      author,
		TgChatIDs:   []int64{chatID},
	}
}
