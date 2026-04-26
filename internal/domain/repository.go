package domain

import "context"

type LinkRepository interface {
	Add(ctx context.Context, link Link) error
	Update(ctx context.Context, link Link) error
	Remove(ctx context.Context, chatID int64, url string) error
	List(ctx context.Context, chatID int64, tag *string) ([]Link, error)
	ListPage(ctx context.Context, limit, offset int) ([]Link, error)
	FindByURL(ctx context.Context, url string) ([]Link, error)
	ListAll(ctx context.Context) ([]Link, error)
}

// LinkOutboxRepository extends LinkRepository with atomic update+outbox write.
// It is used when notifications are delivered asynchronously via transactional outbox.
type LinkOutboxRepository interface {
	UpdateWithOutbox(ctx context.Context, link Link, update LinkUpdate) error
}

type TagRepository interface {
	Add(ctx context.Context, tag Tag) error
	Update(ctx context.Context, chatID int64, url, oldTag, newTag string) error
	Remove(ctx context.Context, chatID int64, url, tag string) error
	List(ctx context.Context, chatID int64, url string) ([]string, error)
}

type ChatRepository interface {
	Add(ctx context.Context, chatID int64) error
	Remove(ctx context.Context, chatID int64) error
	Exists(ctx context.Context, chatID int64) (bool, error)
}
