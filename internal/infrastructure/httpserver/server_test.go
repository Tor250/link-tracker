package httpserver_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"link-tracker/internal/infrastructure/httpserver"

	"github.com/stretchr/testify/assert"
)

type mockSender struct {
	sent map[int64]string
}

func (m *mockSender) SendMessage(chatID int64, text string, _ int) error {
	if m.sent == nil {
		m.sent = make(map[int64]string)
	}
	m.sent[chatID] = text
	return nil
}

func TestServer_HandleUpdates_ValidRequest(t *testing.T) {
	t.Parallel()
	sender := &mockSender{}
	srv := httpserver.NewServer(sender, ":0")

	body := `{"url":"https://github.com/a/b","description":"test","tgChatIds":[123,456]}`
	req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "Обновление: https://github.com/a/b", sender.sent[123])
	assert.Equal(t, "Обновление: https://github.com/a/b", sender.sent[456])
}

func TestServer_HandleUpdates_InvalidJSON(t *testing.T) {
	t.Parallel()
	sender := &mockSender{}
	srv := httpserver.NewServer(sender, ":0")

	req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewReader([]byte(`{invalid}`)))
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Empty(t, sender.sent)
}

func TestServer_HandleUpdates_InvalidSchema(t *testing.T) {
	t.Parallel()
	sender := &mockSender{}
	srv := httpserver.NewServer(sender, ":0")

	body := `{"description":"missing required fields"}`
	req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewReader([]byte(body)))
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Empty(t, sender.sent)
}

func TestServer_HandleUpdates_WrongMethod(t *testing.T) {
	t.Parallel()
	sender := &mockSender{}
	srv := httpserver.NewServer(sender, ":0")

	req := httptest.NewRequest(http.MethodGet, "/updates", nil)
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}
