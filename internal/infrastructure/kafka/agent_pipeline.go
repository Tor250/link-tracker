package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/config"

	kgo "github.com/segmentio/kafka-go"
)

type UpdateProcessor interface {
	Process(ctx context.Context, update domain.LinkUpdate) (domain.LinkUpdate, bool, error)
}

type AgentPipeline struct {
	reader    kafkaReader
	writer    kafkaWriter
	codec     UpdateCodec
	processor UpdateProcessor
	outTopic  string
}

func NewAgentPipeline(cfg *config.Config, processor UpdateProcessor) (*AgentPipeline, error) {
	if processor == nil {
		return nil, errors.New("processor is required")
	}

	codec, err := newCodecFromConfig(cfg)
	if err != nil {
		return nil, err
	}

	reader := kgo.NewReader(kgo.ReaderConfig{
		Brokers:  cfg.KafkaBrokers,
		GroupID:  cfg.AIKafkaGroupID,
		Topic:    cfg.AIKafkaInputTopic,
		MinBytes: 1,
		MaxBytes: defaultReaderMaxBytes,
	})
	writer := &kgo.Writer{
		Addr:                   kgo.TCP(cfg.KafkaBrokers...),
		Topic:                  cfg.AIKafkaOutputTopic,
		AllowAutoTopicCreation: true,
		Balancer:               &kgo.LeastBytes{},
		RequiredAcks:           kgo.RequireAll,
		BatchTimeout:           defaultProducerBatchWait,
	}

	return &AgentPipeline{
		reader:    reader,
		writer:    writer,
		codec:     codec,
		processor: processor,
		outTopic:  cfg.AIKafkaOutputTopic,
	}, nil
}

func (p *AgentPipeline) Run(ctx context.Context) error {
	for {
		msg, err := p.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			return fmt.Errorf("fetch agent message: %w", err)
		}

		if processErr := p.processMessage(ctx, msg); processErr != nil {
			slog.Warn("Failed to process agent message", slog.Any("error", processErr))
		}
		if commitErr := p.reader.CommitMessages(ctx, msg); commitErr != nil {
			return fmt.Errorf("commit agent message: %w", commitErr)
		}
	}
}

func (p *AgentPipeline) Close() error {
	var closeErrors []error
	if p.reader != nil {
		if readerErr := p.reader.Close(); readerErr != nil {
			closeErrors = append(closeErrors, fmt.Errorf("close agent reader: %w", readerErr))
		}
	}
	if p.writer != nil {
		if writerErr := p.writer.Close(); writerErr != nil {
			closeErrors = append(closeErrors, fmt.Errorf("close agent writer: %w", writerErr))
		}
	}
	if len(closeErrors) == 0 {
		return nil
	}
	return errors.Join(closeErrors...)
}

func (p *AgentPipeline) processMessage(ctx context.Context, msg kgo.Message) error {
	update, err := p.codec.Decode(msg.Value)
	if err != nil {
		return fmt.Errorf("decode message: %w", err)
	}

	processed, accepted, err := p.processor.Process(ctx, update)
	if err != nil {
		return fmt.Errorf("process update: %w", err)
	}
	if !accepted {
		return nil
	}

	payload, err := p.codec.Encode(processed)
	if err != nil {
		return fmt.Errorf("encode processed update: %w", err)
	}

	if writeErr := p.writer.WriteMessages(ctx, kgo.Message{
		Key:     messageKey(processed),
		Value:   payload,
		Headers: []kgo.Header{{Key: "format", Value: []byte(p.codec.Format())}},
	}); writeErr != nil {
		return fmt.Errorf("write processed update: %w", writeErr)
	}

	slog.Debug("Agent update published",
		slog.String("topic", p.outTopic),
		slog.Int64("id", processed.ID),
		slog.String("author", strings.TrimSpace(processed.Author)))
	return nil
}

func messageKey(update domain.LinkUpdate) []byte {
	if update.ID > 0 {
		return []byte(strconv.FormatInt(update.ID, 10))
	}
	if len(update.TgChatIDs) > 0 {
		return []byte(strconv.FormatInt(update.TgChatIDs[0], 10))
	}
	return nil
}
