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

type fakeAgentWriter struct {
	messages []kgo.Message
}

func (w *fakeAgentWriter) WriteMessages(_ context.Context, messages ...kgo.Message) error {
	w.messages = append(w.messages, messages...)
	return nil
}

func (w *fakeAgentWriter) Close() error {
	return nil
}

type fakeProcessor struct {
	update   domain.LinkUpdate
	accepted bool
	err      error
}

func (p *fakeProcessor) Process(_ context.Context, _ domain.LinkUpdate) (domain.LinkUpdate, bool, error) {
	if p.err != nil {
		return domain.LinkUpdate{}, false, p.err
	}
	return p.update, p.accepted, nil
}

func TestAgentPipeline_ProcessMessage_BadPayload(t *testing.T) {
	t.Parallel()

	p := &AgentPipeline{
		codec:     NewJSONCodec(),
		processor: &fakeProcessor{},
		writer:    &fakeAgentWriter{},
		outTopic:  "link.processed-updates",
	}

	err := p.processMessage(context.Background(), kgo.Message{
		Value: []byte("{bad-json"),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decode message")
}

func TestAgentPipeline_ProcessMessage_FilteredOut(t *testing.T) {
	t.Parallel()

	writer := &fakeAgentWriter{}
	p := &AgentPipeline{
		codec:     NewJSONCodec(),
		processor: &fakeProcessor{accepted: false},
		writer:    writer,
		outTopic:  "link.processed-updates",
	}
	payload, err := p.codec.Encode(domain.LinkUpdate{
		ID:          1,
		Description: "text",
		TgChatIDs:   []int64{10},
	})
	require.NoError(t, err)

	err = p.processMessage(context.Background(), kgo.Message{Value: payload})
	require.NoError(t, err)
	assert.Empty(t, writer.messages)
}

func TestAgentPipeline_ProcessMessage_Success(t *testing.T) {
	t.Parallel()

	writer := &fakeAgentWriter{}
	p := &AgentPipeline{
		codec: NewJSONCodec(),
		processor: &fakeProcessor{
			update: domain.LinkUpdate{
				ID:          1,
				Description: "summary",
				TgChatIDs:   []int64{10},
				Priority:    "HIGH",
			},
			accepted: true,
		},
		writer:   writer,
		outTopic: "link.processed-updates",
	}
	input, err := p.codec.Encode(domain.LinkUpdate{
		ID:          1,
		Description: "original",
		TgChatIDs:   []int64{10},
	})
	require.NoError(t, err)

	err = p.processMessage(context.Background(), kgo.Message{Value: input})
	require.NoError(t, err)
	require.Len(t, writer.messages, 1)

	out, err := p.codec.Decode(writer.messages[0].Value)
	require.NoError(t, err)
	assert.Equal(t, "summary", out.Description)
	assert.Equal(t, "HIGH", out.Priority)
}

func TestAgentPipeline_ProcessMessage_ProcessorError(t *testing.T) {
	t.Parallel()

	p := &AgentPipeline{
		codec:     NewJSONCodec(),
		processor: &fakeProcessor{err: errors.New("boom")},
		writer:    &fakeAgentWriter{},
		outTopic:  "link.processed-updates",
	}
	input, err := p.codec.Encode(domain.LinkUpdate{
		ID:          1,
		Description: "original",
		TgChatIDs:   []int64{10},
	})
	require.NoError(t, err)

	err = p.processMessage(context.Background(), kgo.Message{Value: input})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "process update")
}

func TestAgentPipeline_Grouping_MultipleUpdates(t *testing.T) {
	t.Parallel()

	now := time.Now()
	p := &AgentPipeline{
		groupWindow: 300 * time.Millisecond,
		groups:      make(map[int64]*chatGroup),
	}

	ready := p.enqueue(now, domain.LinkUpdate{
		ID:          10,
		Description: "minor docs fix",
		TgChatIDs:   []int64{42},
		Priority:    "LOW",
	})
	require.Empty(t, ready)

	ready = p.enqueue(now.Add(100*time.Millisecond), domain.LinkUpdate{
		ID:          11,
		Description: "critical security update",
		TgChatIDs:   []int64{42},
		Priority:    "HIGH",
	})
	require.Empty(t, ready)

	ready = p.flushExpired(now.Add(350 * time.Millisecond))
	require.Len(t, ready, 1)
	assert.Equal(t, []int64{42}, ready[0].TgChatIDs)
	assert.Equal(t, "HIGH", ready[0].Priority)
	assert.Contains(t, ready[0].Description, "1. minor docs fix")
	assert.Contains(t, ready[0].Description, "2. critical security update")
}

func TestAgentPipeline_Grouping_SingleUpdatePassThrough(t *testing.T) {
	t.Parallel()

	now := time.Now()
	p := &AgentPipeline{
		groupWindow: 300 * time.Millisecond,
		groups:      make(map[int64]*chatGroup),
	}

	ready := p.enqueue(now, domain.LinkUpdate{
		ID:          25,
		Description: "regular update",
		TgChatIDs:   []int64{77},
		Priority:    "MEDIUM",
	})
	require.Empty(t, ready)

	ready = p.flushExpired(now.Add(350 * time.Millisecond))
	require.Len(t, ready, 1)
	assert.Equal(t, int64(25), ready[0].ID)
	assert.Equal(t, "regular update", ready[0].Description)
	assert.Equal(t, "MEDIUM", ready[0].Priority)
	assert.Equal(t, []int64{77}, ready[0].TgChatIDs)
}
