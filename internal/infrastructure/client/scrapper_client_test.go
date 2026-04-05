package client_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/client"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScrapperHTTPClient_AddLink_Success(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/links", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	c := client.NewScrapperHTTPClient(ts.URL, ts.Client())
	err := c.AddLink("https://github.com/test/repo", []string{"go"}, 123)
	assert.NoError(t, err)
}

func TestScrapperHTTPClient_AddLink_Conflict(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
	}))
	defer ts.Close()

	c := client.NewScrapperHTTPClient(ts.URL, ts.Client())
	err := c.AddLink("https://github.com/test/repo", []string{"go"}, 123)
	require.ErrorIs(t, err, domain.ErrLinkAlreadyTracked)
}

func TestScrapperHTTPClient_RemoveLink_Success(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/links", r.URL.Path)
		assert.Equal(t, http.MethodDelete, r.Method)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	c := client.NewScrapperHTTPClient(ts.URL, ts.Client())
	err := c.RemoveLink("https://github.com/test/repo", 123)
	assert.NoError(t, err)
}

func TestScrapperHTTPClient_ListLinks_WithTag(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/links", r.URL.Path)
		assert.Equal(t, "123", r.URL.Query().Get("chatId"))
		assert.Equal(t, "work", r.URL.Query().Get("tag"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[{"url":"https://a.com","tags":["work"],"chatId":123}]`))
	}))
	defer ts.Close()

	c := client.NewScrapperHTTPClient(ts.URL, ts.Client())
	links, err := c.ListLinks(123, stringPtr("work"))
	require.NoError(t, err)
	assert.Len(t, links, 1)
	assert.Equal(t, "https://a.com", links[0].URL)
}

func stringPtr(s string) *string {
	return &s
}

func TestScrapperHTTPClient_ListLinks_ErrorStatus(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	c := client.NewScrapperHTTPClient(ts.URL, ts.Client())
	_, err := c.ListLinks(123, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}
