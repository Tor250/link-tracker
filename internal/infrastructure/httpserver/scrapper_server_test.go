package httpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/httpserver"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockScrapperAPI struct {
	registerFn   func(context.Context, int64) error
	unregisterFn func(context.Context, int64) error
	addFn        func(context.Context, int64, string, []string) (domain.Link, error)
	removeFn     func(context.Context, int64, string) error
	listFn       func(context.Context, int64, *string) ([]domain.Link, error)
	listAllFn    func(context.Context, int64) ([]domain.Link, error)
	getCacheFn   func(context.Context, string, interface{}) error
	setCacheFn   func(context.Context, string, interface{}) error
}

func (m *mockScrapperAPI) RegisterChat(ctx context.Context, chatID int64) error {
	if m.registerFn != nil {
		return m.registerFn(ctx, chatID)
	}
	return nil
}
func (m *mockScrapperAPI) UnregisterChat(ctx context.Context, chatID int64) error {
	if m.unregisterFn != nil {
		return m.unregisterFn(ctx, chatID)
	}
	return nil
}
func (m *mockScrapperAPI) AddLink(ctx context.Context, chatID int64, linkURL string, tags []string) (domain.Link, error) {
	if m.addFn != nil {
		return m.addFn(ctx, chatID, linkURL, tags)
	}
	return domain.Link{}, nil
}
func (m *mockScrapperAPI) RemoveLink(ctx context.Context, chatID int64, linkURL string) error {
	if m.removeFn != nil {
		return m.removeFn(ctx, chatID, linkURL)
	}
	return nil
}
func (m *mockScrapperAPI) ListLinks(ctx context.Context, chatID int64, tag *string) ([]domain.Link, error) {
	if m.listFn != nil {
		return m.listFn(ctx, chatID, tag)
	}
	return nil, nil
}
func (m *mockScrapperAPI) ListAllLinks(ctx context.Context, chatID int64) ([]domain.Link, error) {
	if m.listAllFn != nil {
		return m.listAllFn(ctx, chatID)
	}
	return nil, nil
}
func (m *mockScrapperAPI) GetWithCache(ctx context.Context, cacheKey string, result interface{}) error {
	if m.getCacheFn != nil {
		return m.getCacheFn(ctx, cacheKey, result)
	}
	return nil
}
func (m *mockScrapperAPI) Set(ctx context.Context, cacheKey string, result interface{}) error {
	if m.setCacheFn != nil {
		return m.setCacheFn(ctx, cacheKey, result)
	}
	return nil
}

func TestScrapperServer_AddLink_ReturnsJSON(t *testing.T) {
	t.Parallel()
	srv := httpserver.NewScrapperServer(&mockScrapperAPI{
		addFn: func(_ context.Context, chatID int64, linkURL string, tags []string) (domain.Link, error) {
			return domain.Link{URL: linkURL, ChatID: chatID, Tags: tags}, nil
		},
	}, ":0")

	body := `{"link":"https://github.com/a/b","tags":["go"],"chatId":1}`
	req := httptest.NewRequest(http.MethodPost, "/links", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

	var payload map[string]domain.Link
	require.NoError(t, json.NewDecoder(w.Body).Decode(&payload))
	require.Contains(t, payload, "link")
	assert.Equal(t, "https://github.com/a/b", payload["link"].URL)
}

func TestScrapperServer_RegisterChat_NotFound(t *testing.T) {
	t.Parallel()
	srv := httpserver.NewScrapperServer(&mockScrapperAPI{
		registerFn: func(_ context.Context, _ int64) error {
			return domain.ErrChatNotFound
		},
	}, ":0")

	req := httptest.NewRequest(http.MethodPost, "/tg-chat/1", nil)
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	require.Equal(t, http.StatusNotFound, w.Code)
}
