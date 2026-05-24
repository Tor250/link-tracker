package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/config"

	kgo "github.com/segmentio/kafka-go"
)

const (
	defaultAgentPollInterval  = 500 * time.Millisecond
	agentShutdownFlushTimeout = 5 * time.Second
	priorityHigh              = "HIGH"
	priorityMedium            = "MEDIUM"
	priorityLow               = "LOW"
	priorityWeightHigh        = 3
	priorityWeightMedium      = 2
	priorityWeightLow         = 1
)

type UpdateProcessor interface {
	Process(ctx context.Context, update domain.LinkUpdate) (domain.LinkUpdate, bool, error)
}

type chatGroup struct {
	startedAt time.Time
	updates   []domain.LinkUpdate
}

type AgentPipeline struct {
	reader       kafkaReader
	writer       kafkaWriter
	codec        UpdateCodec
	processor    UpdateProcessor
	outTopic     string
	groupWindow  time.Duration
	pollInterval time.Duration
	groups       map[int64]*chatGroup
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
		reader:       reader,
		writer:       writer,
		codec:        codec,
		processor:    processor,
		outTopic:     cfg.AIKafkaOutputTopic,
		groupWindow:  cfg.AIGroupWindow,
		pollInterval: resolveAgentPollInterval(cfg.AIGroupWindow),
		groups:       make(map[int64]*chatGroup),
	}, nil
}

func (p *AgentPipeline) Run(ctx context.Context) error {
	for {
		if flushErr := p.publishUpdates(ctx, p.flushExpired(time.Now())); flushErr != nil {
			slog.Warn("Failed to flush grouped updates", slog.Any("error", flushErr))
		}

		msg, hasMessage, err := p.fetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				p.flushOnShutdown()
				return nil
			}
			return fmt.Errorf("fetch agent message: %w", err)
		}
		if !hasMessage {
			continue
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

	readyUpdates := p.enqueue(time.Now(), processed)
	if publishErr := p.publishUpdates(ctx, readyUpdates); publishErr != nil {
		return publishErr
	}
	return nil
}

func (p *AgentPipeline) fetchMessage(ctx context.Context) (kgo.Message, bool, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, p.pollInterval)
	defer cancel()

	msg, err := p.reader.FetchMessage(fetchCtx)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return kgo.Message{}, false, nil
		}
		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			return kgo.Message{}, false, context.Canceled
		}
		return kgo.Message{}, false, fmt.Errorf("fetch message: %w", err)
	}
	return msg, true, nil
}

func (p *AgentPipeline) flushOnShutdown() {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), agentShutdownFlushTimeout)
	defer cancel()
	if flushErr := p.publishUpdates(shutdownCtx, p.flushAll()); flushErr != nil {
		slog.Warn("Failed to flush grouped updates on shutdown", slog.Any("error", flushErr))
	}
}

func (p *AgentPipeline) enqueue(now time.Time, update domain.LinkUpdate) []domain.LinkUpdate {
	ready := p.flushExpired(now)
	for _, chatID := range update.TgChatIDs {
		scoped := update
		scoped.TgChatIDs = []int64{chatID}
		if p.groupWindow <= 0 {
			ready = append(ready, scoped)
			continue
		}
		group, exists := p.groups[chatID]
		if !exists {
			group = &chatGroup{startedAt: now, updates: make([]domain.LinkUpdate, 0, 1)}
			p.groups[chatID] = group
		}
		group.updates = append(group.updates, scoped)
	}
	return ready
}

func (p *AgentPipeline) flushExpired(now time.Time) []domain.LinkUpdate {
	if p.groupWindow <= 0 {
		return nil
	}

	ready := make([]domain.LinkUpdate, 0)
	for chatID, group := range p.groups {
		if now.Sub(group.startedAt) < p.groupWindow {
			continue
		}
		ready = append(ready, mergeGroupedUpdates(chatID, group.updates))
		delete(p.groups, chatID)
	}
	sort.SliceStable(ready, func(i, j int) bool {
		return ready[i].ID < ready[j].ID
	})
	return ready
}

func (p *AgentPipeline) flushAll() []domain.LinkUpdate {
	ready := make([]domain.LinkUpdate, 0, len(p.groups))
	for chatID, group := range p.groups {
		ready = append(ready, mergeGroupedUpdates(chatID, group.updates))
		delete(p.groups, chatID)
	}
	sort.SliceStable(ready, func(i, j int) bool {
		return ready[i].ID < ready[j].ID
	})
	return ready
}

func (p *AgentPipeline) publishUpdates(ctx context.Context, updates []domain.LinkUpdate) error {
	for _, update := range updates {
		payload, err := p.codec.Encode(update)
		if err != nil {
			return fmt.Errorf("encode processed update: %w", err)
		}

		if writeErr := p.writer.WriteMessages(ctx, kgo.Message{
			Key:     messageKey(update),
			Value:   payload,
			Headers: []kgo.Header{{Key: "format", Value: []byte(p.codec.Format())}},
		}); writeErr != nil {
			return fmt.Errorf("write processed update: %w", writeErr)
		}

		slog.Debug("Agent update published",
			slog.String("topic", p.outTopic),
			slog.Int64("id", update.ID),
			slog.String("author", strings.TrimSpace(update.Author)),
			slog.Any("chat_ids", update.TgChatIDs),
			slog.String("priority", update.Priority))
	}
	return nil
}

func mergeGroupedUpdates(chatID int64, updates []domain.LinkUpdate) domain.LinkUpdate {
	if len(updates) == 0 {
		return domain.LinkUpdate{TgChatIDs: []int64{chatID}, Priority: priorityMedium}
	}
	if len(updates) == 1 {
		single := updates[0]
		single.TgChatIDs = []int64{chatID}
		return single
	}

	merged := updates[0]
	merged.TgChatIDs = []int64{chatID}
	merged.Priority = maxPriority(updates)
	merged.Description = mergeDescription(updates)
	return merged
}

func mergeDescription(updates []domain.LinkUpdate) string {
	var b strings.Builder
	for idx, update := range updates {
		text := strings.TrimSpace(update.Description)
		if text == "" {
			text = strings.TrimSpace(update.URL)
		}
		if text == "" {
			text = "update"
		}
		_, _ = fmt.Fprintf(&b, "%d. %s", idx+1, text)
		if idx < len(updates)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func maxPriority(updates []domain.LinkUpdate) string {
	best := priorityLow
	bestWeight := priorityWeight(best)
	for _, update := range updates {
		current := normalizePriority(update.Priority)
		weight := priorityWeight(current)
		if weight > bestWeight {
			best = current
			bestWeight = weight
		}
	}
	return best
}

func normalizePriority(priority string) string {
	switch strings.ToUpper(strings.TrimSpace(priority)) {
	case priorityHigh:
		return priorityHigh
	case priorityLow:
		return priorityLow
	default:
		return priorityMedium
	}
}

func priorityWeight(priority string) int {
	switch priority {
	case priorityHigh:
		return priorityWeightHigh
	case priorityMedium:
		return priorityWeightMedium
	default:
		return priorityWeightLow
	}
}

func resolveAgentPollInterval(window time.Duration) time.Duration {
	if window <= 0 {
		return defaultAgentPollInterval
	}
	if window < defaultAgentPollInterval {
		return window
	}
	return defaultAgentPollInterval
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
