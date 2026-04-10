package repository

import (
	"errors"
	"sync"
)

var ErrChatNotFound = errors.New("chat not found")

type InMemoryChatRepo struct {
	mu    sync.RWMutex
	chats map[int64]bool
}

func NewInMemoryChatRepo() *InMemoryChatRepo {
	return &InMemoryChatRepo{
		chats: make(map[int64]bool),
	}
}

func (r *InMemoryChatRepo) Add(chatID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chats[chatID] = true
	return nil
}

func (r *InMemoryChatRepo) Remove(chatID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.chats[chatID] {
		return ErrChatNotFound
	}
	delete(r.chats, chatID)
	return nil
}

func (r *InMemoryChatRepo) Exists(chatID int64) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.chats[chatID], nil
}
