package repository

import (
	"context"
	"sync"

	"link-tracker/internal/domain"
)

type InMemoryChatRepo struct {
	mu    sync.RWMutex
	chats map[int64]bool
}

func NewInMemoryChatRepo() *InMemoryChatRepo {
	return &InMemoryChatRepo{
		chats: make(map[int64]bool),
	}
}

func (r *InMemoryChatRepo) Add(_ context.Context, chatID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chats[chatID] = true
	return nil
}

func (r *InMemoryChatRepo) Remove(_ context.Context, chatID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.chats[chatID] {
		return domain.ErrChatNotFound
	}
	delete(r.chats, chatID)
	return nil
}

func (r *InMemoryChatRepo) Exists(_ context.Context, chatID int64) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.chats[chatID], nil
}
