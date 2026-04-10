package repository

import (
	"context"
	"errors"
	"link-tracker/internal/domain"
	"sync"
)

var ErrUserNotFound = errors.New("user not found")

// InMemoryUserRepo - реализация UserRepository в памяти
type InMemoryUserRepo struct {
	mu   sync.RWMutex
	data map[int64]domain.User
}

func NewInMemoryUserRepo() *InMemoryUserRepo {
	return &InMemoryUserRepo{
		data: make(map[int64]domain.User),
	}
}

func (r *InMemoryUserRepo) Upsert(_ context.Context, user *domain.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if user == nil {
		return errors.New("user is nil")
	}
	r.data[user.ID] = *user
	return nil
}

func (r *InMemoryUserRepo) Get(_ context.Context, id int64) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if user, ok := r.data[id]; ok {
		copyUser := user
		return &copyUser, nil
	}
	return nil, ErrUserNotFound // Get возвращает ErrUserNotFound, если пользователь не найден.
}
