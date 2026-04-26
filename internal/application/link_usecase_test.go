package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"link-tracker/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockLinkRepo struct{ mock.Mock }

func (m *mockLinkRepo) Add(ctx context.Context, l domain.Link) error {
	args := m.Called(ctx, l)
	return args.Error(0)
}
func (m *mockLinkRepo) Update(ctx context.Context, l domain.Link) error {
	args := m.Called(ctx, l)
	return args.Error(0)
}
func (m *mockLinkRepo) Remove(ctx context.Context, cid int64, url string) error {
	args := m.Called(ctx, cid, url)
	return args.Error(0)
}
func (m *mockLinkRepo) List(ctx context.Context, cid int64, tag *string) ([]domain.Link, error) {
	args := m.Called(ctx, cid, tag)
	return args.Get(0).([]domain.Link), args.Error(1)
}
func (m *mockLinkRepo) FindByURL(ctx context.Context, url string) ([]domain.Link, error) {
	args := m.Called(ctx, url)
	return args.Get(0).([]domain.Link), args.Error(1)
}
func (m *mockLinkRepo) ListAll(ctx context.Context) ([]domain.Link, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Link), args.Error(1)
}

type mockChatRepo struct{ mock.Mock }

func (m *mockChatRepo) Add(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockChatRepo) Remove(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockChatRepo) Exists(ctx context.Context, id int64) (bool, error) {
	args := m.Called(ctx, id)
	return args.Bool(0), args.Error(1)
}

type mockGHClient struct{ mock.Mock }

func (m *mockGHClient) GetLastUpdated(ctx context.Context, owner, repo string) (time.Time, error) {
	args := m.Called(ctx, owner, repo)
	return args.Get(0).(time.Time), args.Error(1)
}

type mockBotNotifier struct{ mock.Mock }

func (m *mockBotNotifier) Notify(ctx context.Context, u domain.LinkUpdate) error {
	return m.Called(ctx, u).Error(0)
}

func TestLinkUseCase_AddLink_Success(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(1)).Return(true, nil)
	linkRepo.On("Add", ctx, mock.MatchedBy(func(l domain.Link) bool {
		return l.URL == "https://github.com/a/b" && l.ChatID == 1 && !l.UpdatedAt.IsZero()
	})).Return(nil)

	link, err := uc.AddLink(ctx, 1, "https://github.com/a/b", []string{"go"})
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/a/b", link.URL)
	assert.Equal(t, int64(1), link.ChatID)
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_AddLink_InvalidChat(t *testing.T) {
	ctx := context.Background()
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(nil, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(999)).Return(false, nil)

	_, err := uc.AddLink(ctx, 999, "https://github.com/a/b", nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrChatNotFound)
}

func TestLinkUseCase_RemoveLink_Success(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(1)).Return(true, nil)
	linkRepo.On("Remove", ctx, int64(1), "https://github.com/a/b").Return(nil)

	err := uc.RemoveLink(ctx, 1, "https://github.com/a/b")
	require.NoError(t, err)
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_RemoveLink_ChatNotFound(t *testing.T) {
	ctx := context.Background()
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(nil, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(2)).Return(false, nil)

	err := uc.RemoveLink(ctx, 2, "https://github.com/a/b")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrChatNotFound)
}

func TestLinkUseCase_RemoveLink_NotFound(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(1)).Return(true, nil)
	linkRepo.On("Remove", ctx, int64(1), "https://missing").Return(errors.New("not found"))

	err := uc.RemoveLink(ctx, 1, "https://missing")
	require.Error(t, err)
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_ListLinks_WithTagFilter(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	uc := NewLinkUseCase(linkRepo, nil, nil, nil, nil)

	expected := []domain.Link{{URL: "https://a.com", Tags: []string{"work"}}}
	linkRepo.On("List", ctx, int64(1), mock.MatchedBy(func(t *string) bool {
		return t != nil && *t == "work"
	})).Return(expected, nil)

	tag := "work"
	links, err := uc.ListLinks(ctx, 1, &tag)
	require.NoError(t, err)
	assert.Equal(t, expected, links)
	linkRepo.AssertExpectations(t)
}

func TestCheckAllLinks_GitHub_UpdateDetected(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	gh := new(mockGHClient)
	bot := new(mockBotNotifier)

	uc := NewLinkUseCase(linkRepo, chatRepo, gh, nil, bot)

	oldTime := time.Now().Add(-1 * time.Hour)
	newTime := time.Now()
	testURL := "https://github.com/owner/repo"

	linkRepo.On("ListAll", ctx).Return([]domain.Link{
		{URL: testURL, ChatID: 1, UpdatedAt: oldTime, Tags: []string{}},
	}, nil)
	gh.On("GetLastUpdated", ctx, "owner", "repo").Return(newTime, nil)
	linkRepo.On("Update", ctx, mock.MatchedBy(func(l domain.Link) bool {
		return l.URL == testURL && l.ChatID == 1 && l.UpdatedAt.Equal(newTime)
	})).Return(nil)
	bot.On("Notify", ctx, mock.MatchedBy(func(u domain.LinkUpdate) bool {
		return strings.TrimSpace(u.URL) == testURL && len(u.TgChatIDs) == 1
	})).Return(nil)

	uc.CheckAllLinks(ctx)

	gh.AssertExpectations(t)
	bot.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestCheckAllLinks_APIError_Continues(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	gh := new(mockGHClient)
	uc := NewLinkUseCase(linkRepo, nil, gh, nil, nil)

	linkRepo.On("ListAll", ctx).Return([]domain.Link{
		{URL: "https://github.com/owner/repo", ChatID: 1},
	}, nil)
	gh.On("GetLastUpdated", ctx, "owner", "repo").Return(time.Time{}, errors.New("rate limited"))

	uc.CheckAllLinks(ctx)

	gh.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_RegisterChat_Success(t *testing.T) {
	ctx := context.Background()
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(nil, chatRepo, nil, nil, nil)
	chatRepo.On("Add", ctx, int64(1)).Return(nil)

	err := uc.RegisterChat(ctx, 1)
	require.NoError(t, err)
	chatRepo.AssertExpectations(t)
}
