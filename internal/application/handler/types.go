package handler

import (
	"sync"
)

// BotState represents dialog states.
type BotState int

const (
	StateIdle BotState = iota
	StateWaitingLink
	StateWaitingTags
)

// UserSession represents user's session in dialog.
type UserSession struct {
	State BotState
	Link  string
	Tags  []string
}

// StateStorage is an interface for user state storage.
type StateStorage interface {
	Get(chatID int64) UserSession
	Set(chatID int64, session UserSession)
	Delete(chatID int64)
}

// InMemoryState is an in-memory implementation of StateStorage.
type InMemoryState struct {
	mu     sync.RWMutex
	states map[int64]UserSession
}

func NewInMemoryState() *InMemoryState {
	return &InMemoryState{
		states: make(map[int64]UserSession),
	}
}

func (s *InMemoryState) Get(chatID int64) UserSession {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.states[chatID]
}

func (s *InMemoryState) Set(chatID int64, session UserSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.states[chatID] = session
}

func (s *InMemoryState) Delete(chatID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.states, chatID)
}
