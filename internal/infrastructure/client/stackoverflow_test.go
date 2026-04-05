package client_test

import (
	"context"
	"link-tracker/internal/infrastructure/client"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStackOverflowClient_GetLastUpdated_Success(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/questions/test123")
		assert.Equal(t, "stackoverflow", r.URL.Query().Get("site"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"items":[{"last_activity_date":1705315800}]}`))
	}))
	defer ts.Close()

	c := client.NewStackOverflowClient(ts.Client())
	c.SetBaseURL(ts.URL)

	got, err := c.GetLastUpdated(context.Background(), "test123")
	require.NoError(t, err)
	assert.Equal(t, time.Unix(1705315800, 0), got)
}

func TestStackOverflowClient_GetLastUpdated_ErrorStatus(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer ts.Close()

	c := client.NewStackOverflowClient(ts.Client())
	c.SetBaseURL(ts.URL)

	_, err := c.GetLastUpdated(context.Background(), "test")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "429")
}

func TestStackOverflowClient_GetLastUpdated_EmptyItems(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer ts.Close()

	c := client.NewStackOverflowClient(ts.Client())
	c.SetBaseURL(ts.URL)

	_, err := c.GetLastUpdated(context.Background(), "test")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no items")
}

func TestStackOverflowClient_GetSnapshot_Success(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/questions/test123":
			assert.Equal(t, "stackoverflow", r.URL.Query().Get("site"))
			assert.Equal(t, "withbody", r.URL.Query().Get("filter"))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"items":[{"title":"How to test snapshots?"}]}`))
		case "/questions/test123/answers":
			assert.Equal(t, "stackoverflow", r.URL.Query().Get("site"))
			assert.Equal(t, "activity", r.URL.Query().Get("sort"))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"items":[
					{
						"body":"<p>Hello <strong>world</strong></p><br>more text",
						"creation_date":1705315800,
						"owner":{"display_name":"alice"}
					}
				]
			}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer ts.Close()

	c := client.NewStackOverflowClient(ts.Client())
	c.SetBaseURL(ts.URL)

	got, err := c.GetSnapshot(context.Background(), "test123")
	require.NoError(t, err)
	assert.Contains(t, got.Description, "StackOverflow ответ")
	assert.Contains(t, got.Description, "How to test snapshots?")
	assert.Contains(t, got.Description, "alice")
	assert.Contains(t, got.Description, "Hello world")
}
