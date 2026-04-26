package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"link-tracker/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeOutboxStore struct {
	mu      sync.Mutex
	nextID  int64
	records []OutboxRecord
	status  map[int64]string
}

func newFakeOutboxStore() *fakeOutboxStore {
	return &fakeOutboxStore{
		nextID: 1,
		status: make(map[int64]string),
	}
}

func (s *fakeOutboxStore) Insert(_ context.Context, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := OutboxRecord{
		ID:      s.nextID,
		Payload: payload,
	}
	s.records = append(s.records, record)
	s.status[record.ID] = "pending"
	s.nextID++
	return nil
}

func (s *fakeOutboxStore) ListPending(_ context.Context, limit int) ([]OutboxRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := make([]OutboxRecord, 0, limit)
	for _, record := range s.records {
		if s.status[record.ID] == "pending" {
			pending = append(pending, record)
		}
		if len(pending) >= limit {
			break
		}
	}
	return pending, nil
}

func (s *fakeOutboxStore) MarkSent(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status[id] = "sent"
	return nil
}

func (s *fakeOutboxStore) MarkFailedAttempt(_ context.Context, id int64, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.records {
		if s.records[i].ID == id {
			s.records[i].Attempts++
			break
		}
	}
	return nil
}

func (s *fakeOutboxStore) MarkDead(_ context.Context, id int64, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status[id] = "dead"
	return nil
}

type fakePublisher struct {
	fail bool
}

func (p *fakePublisher) Notify(_ context.Context, _ domain.LinkUpdate) error {
	if p.fail {
		return errors.New("publish failed")
	}
	return nil
}

func TestOutboxNotifier_Insert(t *testing.T) {
	t.Parallel()

	store := newFakeOutboxStore()
	notifier := NewOutboxNotifier(store)

	err := notifier.Notify(context.Background(), domain.LinkUpdate{
		ID:        11,
		URL:       "https://example.com",
		TgChatIDs: []int64{1},
	})
	require.NoError(t, err)

	require.Len(t, store.records, 1)
	var update domain.LinkUpdate
	require.NoError(t, json.Unmarshal(store.records[0].Payload, &update))
	assert.Equal(t, int64(11), update.ID)
}

func TestOutboxDispatcher_SentStatusOnSuccess(t *testing.T) {
	t.Parallel()

	store := newFakeOutboxStore()
	notifier := NewOutboxNotifier(store)
	require.NoError(t, notifier.Notify(context.Background(), domain.LinkUpdate{
		URL:       "https://example.com",
		TgChatIDs: []int64{1},
	}))

	dispatcher := NewOutboxDispatcher(store, &fakePublisher{}, 0, 10, 2)
	require.NoError(t, dispatcher.dispatchBatch(context.Background()))
	assert.Equal(t, "sent", store.status[1])
}

func TestOutboxDispatcher_DeadStatusWhenRetriesExceeded(t *testing.T) {
	t.Parallel()

	store := newFakeOutboxStore()
	notifier := NewOutboxNotifier(store)
	require.NoError(t, notifier.Notify(context.Background(), domain.LinkUpdate{
		URL:       "https://example.com",
		TgChatIDs: []int64{1},
	}))

	dispatcher := NewOutboxDispatcher(store, &fakePublisher{fail: true}, 0, 10, 1)
	require.NoError(t, dispatcher.dispatchBatch(context.Background()))
	assert.Equal(t, "dead", store.status[1])
}
