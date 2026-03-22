package client_test

import (
	"context"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/client"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBotClient_Notify_Success(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		assert.Equal(t, "/updates", w.Header().Get("X-Request-Path"))
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	c := client.NewBotClient(ts.URL, ts.Client())
	err := c.Notify(context.Background(), domain.LinkUpdate{
		URL: "https://test", Description: "x", TgChatIDs: []int64{1},
	})
	require.NoError(t, err)
}

func TestBotClient_Notify_ErrorStatus(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	c := client.NewBotClient(ts.URL, ts.Client())
	err := c.Notify(context.Background(), domain.LinkUpdate{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}
