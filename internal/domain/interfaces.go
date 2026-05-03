package domain

import (
	"context"
	"time"
)

type GitHubClient interface {
	GetLastUpdated(ctx context.Context, owner, repo string) (time.Time, error)
	GetSnapshot(ctx context.Context, owner, repo string) (LinkUpdate, error)
}

type StackOverflowClient interface {
	GetLastUpdated(ctx context.Context, questionID string) (time.Time, error)
	GetSnapshot(ctx context.Context, questionID string) (LinkUpdate, error)
}

type BotNotifier interface {
	Notify(ctx context.Context, update LinkUpdate) error
}

// DeferredBotNotifier marks notifiers that enqueue delivery instead of pushing immediately.
type DeferredBotNotifier interface {
	BotNotifier
	Deferred() bool
}

type CacheClient interface {
	Set(ctx context.Context, key string, value interface{}) error
	Get(ctx context.Context, key string, dest interface{}) error
	Delete(ctx context.Context, key string) error
}
