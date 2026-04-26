package kafka

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"link-tracker/internal/domain"
)

const (
	defaultOutboxPollInterval = 2 * time.Second
	defaultOutboxBatchSize    = 100
	defaultOutboxMaxAttempts  = 3
)

type OutboxStore struct {
	db *sql.DB
}

type OutboxRecord struct {
	ID       int64
	Payload  []byte
	Attempts int
}

type OutboxNotifier struct {
	store outboxStore
}

type OutboxDispatcher struct {
	store        outboxStore
	publisher    domain.BotNotifier
	pollInterval time.Duration
	batchSize    int
	maxAttempts  int
}

type outboxStore interface {
	Insert(ctx context.Context, payload []byte) error
	ListPending(ctx context.Context, limit int) ([]OutboxRecord, error)
	MarkSent(ctx context.Context, id int64) error
	MarkFailedAttempt(ctx context.Context, id int64, lastError string) error
	MarkDead(ctx context.Context, id int64, lastError string) error
}

func NewOutboxStore(db *sql.DB) *OutboxStore {
	return &OutboxStore{db: db}
}

func NewOutboxNotifier(store outboxStore) *OutboxNotifier {
	return &OutboxNotifier{store: store}
}

func (n *OutboxNotifier) Notify(ctx context.Context, update domain.LinkUpdate) error {
	payload, err := json.Marshal(update)
	if err != nil {
		return fmt.Errorf("marshal outbox payload: %w", err)
	}
	if insertErr := n.store.Insert(ctx, payload); insertErr != nil {
		return fmt.Errorf("insert outbox payload: %w", insertErr)
	}
	return nil
}

func (n *OutboxNotifier) Deferred() bool {
	return true
}

func NewOutboxDispatcher(
	store outboxStore,
	publisher domain.BotNotifier,
	pollInterval time.Duration,
	batchSize int,
	maxAttempts int,
) *OutboxDispatcher {
	if pollInterval <= 0 {
		pollInterval = defaultOutboxPollInterval
	}
	if batchSize <= 0 {
		batchSize = defaultOutboxBatchSize
	}
	if maxAttempts <= 0 {
		maxAttempts = defaultOutboxMaxAttempts
	}
	return &OutboxDispatcher{
		store:        store,
		publisher:    publisher,
		pollInterval: pollInterval,
		batchSize:    batchSize,
		maxAttempts:  maxAttempts,
	}
}

func (d *OutboxDispatcher) Run(ctx context.Context) error {
	ticker := time.NewTicker(d.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := d.dispatchBatch(ctx); err != nil {
				slog.Warn("Outbox dispatch batch failed", slog.Any("error", err))
			}
		}
	}
}

func (d *OutboxDispatcher) dispatchBatch(ctx context.Context) error {
	records, err := d.store.ListPending(ctx, d.batchSize)
	if err != nil {
		return fmt.Errorf("list pending outbox records: %w", err)
	}
	if len(records) == 0 {
		return nil
	}

	for _, record := range records {
		var update domain.LinkUpdate
		if unmarshalErr := json.Unmarshal(record.Payload, &update); unmarshalErr != nil {
			if markErr := d.store.MarkDead(ctx, record.ID, fmt.Sprintf("decode outbox payload: %v", unmarshalErr)); markErr != nil {
				return fmt.Errorf("mark dead record %d: %w", record.ID, markErr)
			}
			continue
		}

		if notifyErr := d.publisher.Notify(ctx, update); notifyErr != nil {
			nextAttempt := record.Attempts + 1
			if nextAttempt >= d.maxAttempts {
				if markErr := d.store.MarkDead(ctx, record.ID, notifyErr.Error()); markErr != nil {
					return fmt.Errorf("mark dead record %d: %w", record.ID, markErr)
				}
				continue
			}

			if markErr := d.store.MarkFailedAttempt(ctx, record.ID, notifyErr.Error()); markErr != nil {
				return fmt.Errorf("mark failed record %d: %w", record.ID, markErr)
			}
			continue
		}

		if markSentErr := d.store.MarkSent(ctx, record.ID); markSentErr != nil {
			return fmt.Errorf("mark sent record %d: %w", record.ID, markSentErr)
		}
	}
	return nil
}

func (s *OutboxStore) Insert(ctx context.Context, payload []byte) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO outbox_events (payload, status, attempts, created_at, updated_at)
		VALUES ($1, 'pending', 0, NOW(), NOW())
	`, payload)
	if err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

func (s *OutboxStore) ListPending(ctx context.Context, limit int) ([]OutboxRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, payload, attempts
		FROM outbox_events
		WHERE status = 'pending'
		ORDER BY id
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list pending outbox events: %w", err)
	}
	defer func() { _ = rows.Close() }()

	records := make([]OutboxRecord, 0)
	for rows.Next() {
		var record OutboxRecord
		if scanErr := rows.Scan(&record.ID, &record.Payload, &record.Attempts); scanErr != nil {
			return nil, fmt.Errorf("scan outbox row: %w", scanErr)
		}
		records = append(records, record)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("iterate outbox rows: %w", rowsErr)
	}
	return records, nil
}

func (s *OutboxStore) MarkSent(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE outbox_events
		SET status = 'sent', updated_at = NOW(), sent_at = NOW(), last_error = ''
		WHERE id = $1
	`, id)
	if err != nil {
		return fmt.Errorf("mark outbox sent: %w", err)
	}
	return nil
}

func (s *OutboxStore) MarkFailedAttempt(ctx context.Context, id int64, lastError string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE outbox_events
		SET attempts = attempts + 1, updated_at = NOW(), last_error = $2
		WHERE id = $1
	`, id, lastError)
	if err != nil {
		return fmt.Errorf("mark outbox failed attempt: %w", err)
	}
	return nil
}

func (s *OutboxStore) MarkDead(ctx context.Context, id int64, lastError string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE outbox_events
		SET status = 'dead', attempts = attempts + 1, updated_at = NOW(), last_error = $2
		WHERE id = $1
	`, id, lastError)
	if err != nil {
		return fmt.Errorf("mark outbox dead: %w", err)
	}
	return nil
}
