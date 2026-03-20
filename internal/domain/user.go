package domain

import "context"

// User представляет пользователя Telegram
type User struct {
	ID       int64
	Username string
}

// UserRepository interface для работы с данными пользователей
type UserRepository interface {
	Upsert(ctx context.Context, user *User) error
	Get(ctx context.Context, id int64) (*User, error)
}
