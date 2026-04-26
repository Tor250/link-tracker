package client

import (
	"testing"

	"link-tracker/internal/infrastructure/config"
	kafkainfra "link-tracker/internal/infrastructure/kafka"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBotNotifier_KafkaTransport(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{
		BotTransport:       "kafka",
		KafkaBrokers:       []string{"localhost:9092"},
		KafkaTopic:         "link-updates",
		KafkaMessageFormat: "json",
	}

	notifier, closeFn, err := NewBotNotifier(cfg)
	require.NoError(t, err)
	require.NotNil(t, closeFn)
	assert.IsType(t, &kafkainfra.Producer{}, notifier)
}

func TestNewBotNotifier_HTTPTransport(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{
		BotTransport: "http",
		BotURL:       "http://localhost:8081",
	}

	notifier, closeFn, err := NewBotNotifier(cfg)
	require.NoError(t, err)
	require.NotNil(t, closeFn)
	assert.IsType(t, &BotClient{}, notifier)
}
