package repository_test

import (
	"context"
	"testing"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInMemoryUserRepo_UpsertAndGet(t *testing.T) {
	t.Parallel()
	repo := repository.NewInMemoryUserRepo()
	ctx := context.Background()
	user := &domain.User{
		ID:       123,
		Username: "testuser",
	}
	err := repo.Upsert(ctx, user)
	require.NoError(t, err)
	retrieved, err := repo.Get(ctx, 123)
	require.NoError(t, err)
	require.NotNil(t, retrieved)
	assert.Equal(t, int64(123), retrieved.ID)
	assert.Equal(t, "testuser", retrieved.Username)
}

func TestInMemoryUserRepo_GetNotFound(t *testing.T) {
	t.Parallel()
	repo := repository.NewInMemoryUserRepo()
	ctx := context.Background()
	user, err := repo.Get(ctx, 999)
	require.ErrorIs(t, err, repository.ErrUserNotFound)
	assert.Nil(t, user)
}

func TestInMemoryUserRepo_UpsertUpdate(t *testing.T) {
	t.Parallel()
	repo := repository.NewInMemoryUserRepo()
	ctx := context.Background()
	user1 := &domain.User{ID: 123, Username: "user1"}
	user2 := &domain.User{ID: 123, Username: "user2_updated"}
	_ = repo.Upsert(ctx, user1)
	_ = repo.Upsert(ctx, user2)
	retrieved, err := repo.Get(ctx, 123)
	require.NoError(t, err)
	require.NotNil(t, retrieved)
	assert.Equal(t, "user2_updated", retrieved.Username)
}
