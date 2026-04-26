package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInMemoryChatRepo_AddExistsRemove(t *testing.T) {
	ctx := context.Background()
	repo := NewInMemoryChatRepo()

	_ = repo.Add(ctx, 123)
	exists, _ := repo.Exists(ctx, 123)
	assert.True(t, exists)

	_ = repo.Remove(ctx, 123)
	exists, _ = repo.Exists(ctx, 123)
	assert.False(t, exists)

	err := repo.Remove(ctx, 999)
	assert.Error(t, err)
}
