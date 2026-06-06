package httpserver_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"link-tracker/internal/infrastructure/httpserver"
	metrics "link-tracker/internal/infrastructure/metrics"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func TestServer_HandleUpdates_CountsNotifications(t *testing.T) {
	t.Parallel()
	sender := &mockSender{}
	botMetrics := metrics.NewBotMetrics("")
	metricsSrv := httptest.NewServer(botMetrics.Handler())
	defer metricsSrv.Close()

	srv := httpserver.NewServer(sender, ":0", httpserver.WithBotMetrics(botMetrics))

	body := `{"url":"https://github.com/a/b","description":"test","tgChatIds":[123,456]}`
	req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	resp, err := http.Get(metricsSrv.URL)
	require.NoError(t, err)
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(data), `sent_notification_total 2`)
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
