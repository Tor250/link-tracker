package domain

import (
	"context"
	"time"
)

type GitHubClient interface {
	GetLastUpdated(ctx context.Context, owner, repo string) (time.Time, error)
}

type StackOverflowClient interface {
	GetLastUpdated(ctx context.Context, questionID string) (time.Time, error)
}

type BotNotifier interface {
	Notify(ctx context.Context, update LinkUpdate) error
}
