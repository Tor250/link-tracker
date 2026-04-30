package repository_test

import (
	"context"
	"testing"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInMemoryLinkRepo_AddAndList(t *testing.T) {
	t.Parallel()
	repo := repository.NewInMemoryLinkRepo()
	link := domain.Link{URL: "https://github.com/a/b", ChatID: 123, Tags: []string{"go"}}

	err := repo.Add(context.Background(), link)
	require.NoError(t, err)

	links, err := repo.List(context.Background(), 123, nil)
	require.NoError(t, err)
	assert.Len(t, links, 1)
	assert.Equal(t, "https://github.com/a/b", links[0].URL)
}

func TestInMemoryLinkRepo_ListWithTagFilter(t *testing.T) {
	t.Parallel()
	repo := repository.NewInMemoryLinkRepo()
	_ = repo.Add(context.Background(), domain.Link{URL: "https://a.com", ChatID: 1, Tags: []string{"work"}})
	_ = repo.Add(context.Background(), domain.Link{URL: "https://b.com", ChatID: 1, Tags: []string{"hobby"}})

	links, err := repo.List(context.Background(), 1, stringPtr("work"))
	require.NoError(t, err)
	assert.Len(t, links, 1)
	assert.Equal(t, "https://a.com", links[0].URL)
}

func TestInMemoryLinkRepo_Remove(t *testing.T) {
	t.Parallel()
	repo := repository.NewInMemoryLinkRepo()
	_ = repo.Add(context.Background(), domain.Link{URL: "https://a.com", ChatID: 1})

	err := repo.Remove(context.Background(), 1, "https://a.com")
	require.NoError(t, err)

	links, _ := repo.List(context.Background(), 1, nil)
	assert.Empty(t, links)
}

func stringPtr(s string) *string {
	return &s
}
