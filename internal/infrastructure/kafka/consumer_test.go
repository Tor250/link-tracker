package kafka

import (
	"context"
	"errors"
	"testing"
	"time"

	"link-tracker/internal/domain"

	kgo "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeKafkaWriter struct {
	messages []kgo.Message
}

func (w *fakeKafkaWriter) WriteMessages(_ context.Context, messages ...kgo.Message) error {
	w.messages = append(w.messages, messages...)
	return nil
}

func (w *fakeKafkaWriter) Close() error {
	return nil
}

type flakySender struct {
	failuresLeft int
	sendCount    int
}

func (s *flakySender) SendMessage(_ int64, _ string, _ int) error {
	s.sendCount++
	if s.failuresLeft > 0 {
		s.failuresLeft--
		return errors.New("send failure")
	}
	return nil
}

func TestConsumer_ProcessMessage_DeserializationErrorToDLQ(t *testing.T) {
	t.Parallel()

	dlq := &fakeKafkaWriter{}
	c := &Consumer{
		codec:        NewJSONCodec(),
		dlqWriter:    dlq,
		sender:       &flakySender{},
		maxRetries:   2,
		retryBackoff: time.Millisecond,
	}

	err := c.processMessage(context.Background(), kgo.Message{
		Topic: "link-updates",
		Value: []byte("{bad-json"),
	})
	require.NoError(t, err)
	require.Len(t, dlq.messages, 1)
	assert.Equal(t, []byte(DLQReasonDeserialization), dlq.messages[0].Headers[0].Value)
}

func TestConsumer_ProcessMessage_ValidationErrorToDLQ(t *testing.T) {
	t.Parallel()

	dlq := &fakeKafkaWriter{}
	c := &Consumer{
		codec:        NewJSONCodec(),
		dlqWriter:    dlq,
		sender:       &flakySender{},
		maxRetries:   2,
		retryBackoff: time.Millisecond,
	}

	invalid, err := c.codec.Encode(domain.LinkUpdate{TgChatIDs: []int64{1}})
	require.NoError(t, err)

	err = c.processMessage(context.Background(), kgo.Message{
		Topic: "link-updates",
		Value: invalid,
	})
	require.NoError(t, err)
	require.Len(t, dlq.messages, 1)
	assert.Equal(t, []byte(DLQReasonValidation), dlq.messages[0].Headers[0].Value)
}

func TestConsumer_ProcessMessage_RetryThenSuccess(t *testing.T) {
	t.Parallel()

	dlq := &fakeKafkaWriter{}
	sender := &flakySender{failuresLeft: 1}
	c := &Consumer{
		codec:        NewJSONCodec(),
		dlqWriter:    dlq,
		sender:       sender,
		maxRetries:   3,
		retryBackoff: time.Millisecond,
	}

	payload, err := c.codec.Encode(domain.LinkUpdate{
		URL:       "https://github.com/example/repo",
		TgChatIDs: []int64{1},
	})
	require.NoError(t, err)

	err = c.processMessage(context.Background(), kgo.Message{
		Topic: "link-updates",
		Value: payload,
	})
	require.NoError(t, err)
	assert.Equal(t, 2, sender.sendCount)
	assert.Empty(t, dlq.messages)
}

func TestConsumer_ProcessMessage_RetryExhaustedToDLQ(t *testing.T) {
	t.Parallel()

	dlq := &fakeKafkaWriter{}
	sender := &flakySender{failuresLeft: 10}
	c := &Consumer{
		codec:        NewJSONCodec(),
		dlqWriter:    dlq,
		sender:       sender,
		maxRetries:   2,
		retryBackoff: time.Millisecond,
	}

	payload, err := c.codec.Encode(domain.LinkUpdate{
		URL:       "https://github.com/example/repo",
		TgChatIDs: []int64{1},
	})
	require.NoError(t, err)

	err = c.processMessage(context.Background(), kgo.Message{
		Topic: "link-updates",
		Value: payload,
	})
	require.NoError(t, err)
	require.Len(t, dlq.messages, 1)
	assert.Equal(t, []byte(DLQReasonProcessing), dlq.messages[0].Headers[0].Value)
}
