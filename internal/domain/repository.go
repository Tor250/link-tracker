package domain

import "context"

type LinkRepository interface {
	Add(ctx context.Context, link Link) error
	Update(ctx context.Context, link Link) error
	Remove(ctx context.Context, chatID int64, url string) error
	List(ctx context.Context, chatID int64, tag *string) ([]Link, error)
	FindByURL(ctx context.Context, url string) ([]Link, error)
	ListAll(ctx context.Context) ([]Link, error)
}

type ChatRepository interface {
	Add(chatID int64) error
	Remove(chatID int64) error
	Exists(chatID int64) (bool, error)
}
