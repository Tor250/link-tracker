package application

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"link-tracker/internal/domain"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockLinkRepo struct{ mock.Mock }

func (m *mockLinkRepo) Add(ctx context.Context, l domain.Link) error {
	return m.Called(ctx, l).Error(0)
}
func (m *mockLinkRepo) Update(ctx context.Context, l domain.Link) error {
	return m.Called(ctx, l).Error(0)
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

func (m *mockChatRepo) Add(id int64) error    { return m.Called(id).Error(0) }
func (m *mockChatRepo) Remove(id int64) error { return m.Called(id).Error(0) }
func (m *mockChatRepo) Exists(id int64) (bool, error) {
	args := m.Called(id)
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
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", int64(1)).Return(true, nil)
	linkRepo.On("List", mock.Anything, int64(1), (*string)(nil)).Return([]domain.Link{}, nil)
	linkRepo.On("Add", mock.Anything, mock.MatchedBy(func(l domain.Link) bool {
		return l.URL == "https://github.com/a/b" && l.ChatID == 1 && !l.UpdatedAt.IsZero()
	})).Return(nil)

	body := `{"link":"https://github.com/a/b","tags":["go"],"chatId":1}`
	req := httptest.NewRequest(http.MethodPost, "/links", bytes.NewReader([]byte(body)))
	w := httptest.NewRecorder()

	uc.AddLink(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_AddLink_Duplicate(t *testing.T) {
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", int64(1)).Return(true, nil)
	linkRepo.On("List", mock.Anything, int64(1), (*string)(nil)).Return([]domain.Link{
		{URL: "https://github.com/a/b", ChatID: 1},
	}, nil)

	body := `{"link":"https://github.com/a/b","tags":["go"],"chatId":1}`
	req := httptest.NewRequest(http.MethodPost, "/links", bytes.NewReader([]byte(body)))
	w := httptest.NewRecorder()

	uc.AddLink(w, req)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), "link already tracked")
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_AddLink_InvalidChat(t *testing.T) {
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(nil, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", int64(999)).Return(false, nil)

	body := `{"link":"https://github.com/a/b","chatId":999}`
	req := httptest.NewRequest(http.MethodPost, "/links", bytes.NewReader([]byte(body)))
	w := httptest.NewRecorder()

	uc.AddLink(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "chat not registered")
}

func TestLinkUseCase_RemoveLink_Success(t *testing.T) {
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", int64(1)).Return(true, nil)
	linkRepo.On("Remove", mock.Anything, int64(1), "https://github.com/a/b").Return(nil)

	body := `{"link":"https://github.com/a/b","chatId":1}`
	req := httptest.NewRequest(http.MethodDelete, "/links", bytes.NewReader([]byte(body)))
	w := httptest.NewRecorder()

	uc.RemoveLink(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_RemoveLink_ChatNotFound(t *testing.T) {
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(nil, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", int64(2)).Return(false, nil)

	body := `{"link":"https://github.com/a/b","chatId":2}`
	req := httptest.NewRequest(http.MethodDelete, "/links", bytes.NewReader([]byte(body)))
	w := httptest.NewRecorder()

	uc.RemoveLink(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "chat not registered")
}

func TestLinkUseCase_RemoveLink_NotFound(t *testing.T) {
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", int64(1)).Return(true, nil)
	linkRepo.On("Remove", mock.Anything, int64(1), "https://missing").Return(errors.New("not found"))

	body := `{"link":"https://missing","chatId":1}`
	req := httptest.NewRequest(http.MethodDelete, "/links", bytes.NewReader([]byte(body)))
	w := httptest.NewRecorder()

	uc.RemoveLink(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_ListLinks_WithTagFilter(t *testing.T) {
	linkRepo := new(mockLinkRepo)
	uc := NewLinkUseCase(linkRepo, nil, nil, nil, nil)

	expected := []domain.Link{{URL: "https://a.com", Tags: []string{"work"}}}
	linkRepo.On("List", mock.Anything, int64(1), mock.MatchedBy(func(t *string) bool {
		return t != nil && *t == "work"
	})).Return(expected, nil)

	req := httptest.NewRequest(http.MethodGet, "/links?chatId=1&tag=work", nil)
	w := httptest.NewRecorder()

	uc.ListLinks(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	linkRepo.AssertExpectations(t)
}

func TestCheckAllLinks_GitHub_UpdateDetected(t *testing.T) {
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	gh := new(mockGHClient)
	bot := new(mockBotNotifier)

	uc := NewLinkUseCase(linkRepo, chatRepo, gh, nil, bot)

	oldTime := time.Now().Add(-1 * time.Hour)
	newTime := time.Now()
	testURL := "https://github.com/owner/repo"

	linkRepo.On("ListAll", mock.Anything).Return([]domain.Link{
		{URL: testURL, ChatID: 1, UpdatedAt: oldTime, Tags: []string{}},
	}, nil)
	gh.On("GetLastUpdated", mock.Anything, "owner", "repo").Return(newTime, nil)
	bot.On("Notify", mock.Anything, mock.MatchedBy(func(u domain.LinkUpdate) bool {
		return strings.TrimSpace(u.URL) == testURL && len(u.TgChatIDs) == 1
	})).Return(nil)
	linkRepo.On("Update", mock.Anything, mock.MatchedBy(func(l domain.Link) bool {
		return strings.TrimSpace(l.URL) == testURL &&
			l.ChatID == 1 &&
			l.UpdatedAt.Equal(newTime)
	})).Return(nil)

	uc.CheckAllLinks(context.Background())

	gh.AssertExpectations(t)
	bot.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestCheckAllLinks_APIError_Continues(t *testing.T) {
	linkRepo := new(mockLinkRepo)
	gh := new(mockGHClient)
	uc := NewLinkUseCase(linkRepo, nil, gh, nil, nil)

	linkRepo.On("ListAll", mock.Anything).Return([]domain.Link{
		{URL: "https://github.com/owner/repo", ChatID: 1},
	}, nil)
	gh.On("GetLastUpdated", mock.Anything, "owner", "repo").Return(time.Time{}, errors.New("rate limited"))

	uc.CheckAllLinks(context.Background())

	gh.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_RegisterChat_Success(t *testing.T) {
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(nil, chatRepo, nil, nil, nil)
	chatRepo.On("Add", int64(1)).Return(nil)

	req := httptest.NewRequest(http.MethodPost, "/tg-chat/1", nil)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "1")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	uc.RegisterChat(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	chatRepo.AssertExpectations(t)
}

func TestParseStackOverflowID_StripsQueryAndFragment(t *testing.T) {
	id := parseStackOverflowID("https://stackoverflow.com/questions/12345/title?utm_source=test#answer-1")
	assert.Equal(t, "12345", id)
}
