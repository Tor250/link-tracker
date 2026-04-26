package kafka

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/config"

	kgo "github.com/segmentio/kafka-go"
)

const defaultProducerBatchWait = 500 * time.Millisecond

type Producer struct {
	writer *kgo.Writer
	codec  UpdateCodec
	topic  string
}

func NewProducer(cfg *config.Config) (*Producer, error) {
	codec, err := newCodecFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	writer := &kgo.Writer{
		Addr:                   kgo.TCP(cfg.KafkaBrokers...),
		Topic:                  cfg.KafkaTopic,
		AllowAutoTopicCreation: true,
		Balancer:               &kgo.LeastBytes{},
		RequiredAcks:           kgo.RequireAll,
		BatchTimeout:           defaultProducerBatchWait,
	}
	return &Producer{
		writer: writer,
		codec:  codec,
		topic:  cfg.KafkaTopic,
	}, nil
}

func (p *Producer) Notify(ctx context.Context, update domain.LinkUpdate) error {
	value, err := p.codec.Encode(update)
	if err != nil {
		return fmt.Errorf("encode update: %w", err)
	}

	key := strconv.FormatInt(update.ID, 10)
	if update.ID == 0 && len(update.TgChatIDs) > 0 {
		key = strconv.FormatInt(update.TgChatIDs[0], 10)
	}

	if writeErr := p.writer.WriteMessages(ctx, kgo.Message{
		Key:   []byte(key),
		Value: value,
		Headers: []kgo.Header{
			{Key: "format", Value: []byte(p.codec.Format())},
		},
	}); writeErr != nil {
		return fmt.Errorf("write kafka message: %w", writeErr)
	}

	slog.Debug("Notification published to Kafka",
		slog.String("topic", p.topic),
		slog.String("format", p.codec.Format()),
		slog.Int64("id", update.ID),
		slog.String("url", strings.TrimSpace(update.URL)))
	return nil
}

func (p *Producer) Close() error {
	if p.writer == nil {
		return nil
	}
	if err := p.writer.Close(); err != nil {
		return fmt.Errorf("close kafka writer: %w", err)
	}
	return nil
}

func newCodecFromConfig(cfg *config.Config) (UpdateCodec, error) {
	switch cfg.KafkaMessageFormat {
	case "avro":
		codec, err := NewAvroCodec(context.Background(), cfg.KafkaSchemaRegistryURL, cfg.KafkaTopic)
		if err != nil {
			return nil, fmt.Errorf("initialize avro codec: %w", err)
		}
		return codec, nil
	default:
		return NewJSONCodec(), nil
	}
}
