package repository

import (
	"context"
	"errors"
	"link-tracker/internal/domain"
	"sync"
)

var ErrUserNotFound = errors.New("user not found")

// InMemoryUserRepo - in-memory реализация UserRepository
type InMemoryUserRepo struct {
	mu   sync.RWMutex
	data map[int64]*domain.User // Храним указатель, чтобы избегать копирования и поддерживать мутабельность
}

func NewInMemoryUserRepo() *InMemoryUserRepo {
	return &InMemoryUserRepo{
		data: make(map[int64]*domain.User),
	}
}

func (r *InMemoryUserRepo) Upsert(_ context.Context, user *domain.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data[user.ID] = user
	return nil
}

func (r *InMemoryUserRepo) Get(_ context.Context, id int64) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if user, ok := r.data[id]; ok {
		return user, nil
	}
	return nil, ErrUserNotFound // Get возвращает ErrUserNotFound, если пользователь не найден
}
