package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/config"

	kgo "github.com/segmentio/kafka-go"
)

const (
	DLQReasonDeserialization = "deserialization_error"
	DLQReasonValidation      = "validation_error"
	DLQReasonProcessing      = "processing_error"
	defaultReaderMaxBytes    = 10 * 1024 * 1024
	defaultWriterBatchWait   = 500 * time.Millisecond
)

type TelegramSender interface {
	SendMessage(chatID int64, text string, replyTo int) error
}

type Consumer struct {
	reader       kafkaReader
	dlqWriter    kafkaWriter
	codec        UpdateCodec
	sender       TelegramSender
	maxRetries   int
	retryBackoff time.Duration
}

type kafkaReader interface {
	FetchMessage(ctx context.Context) (kgo.Message, error)
	CommitMessages(ctx context.Context, msgs ...kgo.Message) error
	Close() error
}

type kafkaWriter interface {
	WriteMessages(ctx context.Context, msgs ...kgo.Message) error
	Close() error
}

type DLQMessage struct {
	Reason    string    `json:"reason"`
	Error     string    `json:"error"`
	Payload   string    `json:"payload"`
	Topic     string    `json:"topic"`
	Partition int       `json:"partition"`
	Offset    int64     `json:"offset"`
	Attempts  int       `json:"attempts"`
	CreatedAt time.Time `json:"createdAt"`
}

func NewConsumer(cfg *config.Config, sender TelegramSender) (*Consumer, error) {
	codec, err := newCodecFromConfig(cfg)
	if err != nil {
		return nil, err
	}

	reader := kgo.NewReader(kgo.ReaderConfig{
		Brokers:  cfg.KafkaBrokers,
		GroupID:  cfg.KafkaGroupID,
		Topic:    cfg.KafkaTopic,
		MinBytes: 1,
		MaxBytes: defaultReaderMaxBytes,
	})
	dlqWriter := &kgo.Writer{
		Addr:                   kgo.TCP(cfg.KafkaBrokers...),
		Topic:                  cfg.KafkaDLQTopic,
		AllowAutoTopicCreation: true,
		Balancer:               &kgo.LeastBytes{},
		RequiredAcks:           kgo.RequireAll,
		BatchTimeout:           defaultWriterBatchWait,
	}

	return &Consumer{
		reader:       reader,
		dlqWriter:    dlqWriter,
		codec:        codec,
		sender:       sender,
		maxRetries:   cfg.KafkaMaxRetries,
		retryBackoff: cfg.KafkaRetryBackoff,
	}, nil
}

func (c *Consumer) Run(ctx context.Context) error {
	for {
		message, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			return fmt.Errorf("fetch kafka message: %w", err)
		}

		processErr := c.processMessage(ctx, message)
		if processErr != nil {
			slog.Warn("Failed to process Kafka notification", slog.Any("error", processErr))
		}

		commitErr := c.reader.CommitMessages(ctx, message)
		if commitErr != nil {
			return fmt.Errorf("commit kafka message: %w", commitErr)
		}
	}
}

func (c *Consumer) Close() error {
	var closeErrors []error
	if c.reader != nil {
		readerErr := c.reader.Close()
		if readerErr != nil {
			closeErrors = append(closeErrors, fmt.Errorf("close kafka reader: %w", readerErr))
		}
	}
	if c.dlqWriter != nil {
		dlqErr := c.dlqWriter.Close()
		if dlqErr != nil {
			closeErrors = append(closeErrors, fmt.Errorf("close dlq writer: %w", dlqErr))
		}
	}
	if len(closeErrors) == 0 {
		return nil
	}
	return errors.Join(closeErrors...)
}

func (c *Consumer) processMessage(ctx context.Context, message kgo.Message) error {
	update, err := c.codec.Decode(message.Value)
	if err != nil {
		return c.writeDLQ(ctx, message, DLQReasonDeserialization, err, 0)
	}

	validateErr := validateUpdate(update)
	if validateErr != nil {
		return c.writeDLQ(ctx, message, DLQReasonValidation, validateErr, 0)
	}

	attempt := 0
	for {
		attempt++
		processErr := c.processUpdate(update)
		if processErr == nil {
			return nil
		}

		if attempt > c.maxRetries {
			return c.writeDLQ(ctx, message, DLQReasonProcessing, processErr, attempt)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("consumer context canceled: %w", ctx.Err())
		case <-time.After(c.retryBackoff):
		}
	}
}

func (c *Consumer) processUpdate(update domain.LinkUpdate) error {
	messageText := strings.TrimSpace(update.Description)
	if messageText == "" {
		messageText = strings.TrimSpace(update.URL)
	}
	if messageText == "" {
		return errors.New("message text is required")
	}
	if priority := strings.TrimSpace(update.Priority); priority != "" {
		messageText = fmt.Sprintf("[%s] %s", priority, messageText)
	}

	for _, chatID := range update.TgChatIDs {
		if err := c.sender.SendMessage(chatID, fmt.Sprintf("Обновление: %s", messageText), 0); err != nil {
			return fmt.Errorf("send message to chat %d: %w", chatID, err)
		}
	}
	return nil
}

func (c *Consumer) writeDLQ(ctx context.Context, source kgo.Message, reason string, err error, attempts int) error {
	dlq := DLQMessage{
		Reason:    reason,
		Error:     err.Error(),
		Payload:   string(source.Value),
		Topic:     source.Topic,
		Partition: source.Partition,
		Offset:    source.Offset,
		Attempts:  attempts,
		CreatedAt: time.Now().UTC(),
	}
	payload, marshalErr := json.Marshal(dlq)
	if marshalErr != nil {
		return fmt.Errorf("marshal dlq message: %w", marshalErr)
	}

	if writeErr := c.dlqWriter.WriteMessages(ctx, kgo.Message{
		Key:   source.Key,
		Value: payload,
		Headers: []kgo.Header{
			{Key: "reason", Value: []byte(reason)},
		},
	}); writeErr != nil {
		return fmt.Errorf("write dlq message: %w", writeErr)
	}

	slog.Warn("Message moved to DLQ",
		slog.String("reason", reason),
		slog.String("topic", source.Topic),
		slog.Int64("offset", source.Offset))
	return nil
}

func validateUpdate(update domain.LinkUpdate) error {
	if strings.TrimSpace(update.URL) == "" && strings.TrimSpace(update.Description) == "" {
		return errors.New("url or description is required")
	}
	if len(update.TgChatIDs) == 0 {
		return errors.New("tgChatIds are required")
	}
	return nil
}
