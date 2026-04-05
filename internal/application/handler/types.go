package handler

import (
	"sync"
)

// Message - минимальная внутренняя модель сообщения Telegram.
type Message struct {
	ChatID    int64
	UserID    int64
	Username  string
	Text      string
	MessageID int
}

// BotState представляет состояния диалога
type BotState int

const (
	StateIdle BotState = iota
	StateWaitingLink
	StateWaitingTags
)

// UserSession представляет сессию пользователя в диалоге
type UserSession struct {
	State BotState
	Link  string
	Tags  []string
}

// StateStorage - интерфейс для хранения состояния пользователя
type StateStorage interface {
	Get(chatID int64) UserSession
	Set(chatID int64, session UserSession)
	Delete(chatID int64)
}

// InMemoryState - реализация StateStorage в памяти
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
