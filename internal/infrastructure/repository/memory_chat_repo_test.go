package repository

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInMemoryChatRepo_AddExistsRemove(t *testing.T) {
	repo := NewInMemoryChatRepo()

	_ = repo.Add(123)
	exists, _ := repo.Exists(123)
	assert.True(t, exists)

	_ = repo.Remove(123)
	exists, _ = repo.Exists(123)
	assert.False(t, exists)

	err := repo.Remove(999)
	assert.Error(t, err)
}
