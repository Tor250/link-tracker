package client_test

import (
	"context"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/client"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBotClient_Notify_Success(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/updates", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	c := client.NewBotClient(ts.URL, ts.Client())
	err := c.Notify(context.Background(), domain.LinkUpdate{
		URL: "https://test", Description: "x", TgChatIDs: []int64{1},
	})
	assert.NoError(t, err)
}

func TestBotClient_Notify_ErrorStatus(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	c := client.NewBotClient(ts.URL, ts.Client())
	err := c.Notify(context.Background(), domain.LinkUpdate{})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}
