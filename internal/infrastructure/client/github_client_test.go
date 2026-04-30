package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGitHubClient_GetLastUpdated_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repos/testowner/testrepo", r.URL.Path)
		assert.Equal(t, "application/vnd.github.v3+json", r.Header.Get("Accept"))
		assert.Equal(t, "LinkTracker-Bot", r.Header.Get("User-Agent"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"updated_at":"2024-01-15T10:30:00Z"}`))
	}))
	defer ts.Close()

	client := NewGitHubClient(ts.Client())
	client.SetBaseURL(ts.URL)

	got, err := client.GetLastUpdated(context.Background(), "testowner", "testrepo")
	require.NoError(t, err)
	expected, _ := time.Parse(time.RFC3339, "2024-01-15T10:30:00Z")
	assert.Equal(t, expected, got)
}

func TestGitHubClient_GetLastUpdated_ErrorStatus(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer ts.Close()

	client := NewGitHubClient(ts.Client())
	client.SetBaseURL(ts.URL)

	_, err := client.GetLastUpdated(context.Background(), "owner", "repo")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "403")
}

func TestGitHubClient_GetSnapshot_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repos/testowner/testrepo/issues", r.URL.Path)
		assert.Equal(t, "application/vnd.github.v3+json", r.Header.Get("Accept"))
		assert.Equal(t, "LinkTracker-Bot", r.Header.Get("User-Agent"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[
			{
				"title":"Fix bug",
				"body":"<p>Hello world</p>",
				"created_at":"2024-01-15T10:30:00Z",
				"user":{"login":"octocat"},
				"pull_request":{}
			}
		]`))
	}))
	defer ts.Close()

	client := NewGitHubClient(ts.Client())
	client.SetBaseURL(ts.URL)

	got, err := client.GetSnapshot(context.Background(), "testowner", "testrepo")
	require.NoError(t, err)
	assert.Contains(t, got.Description, "GitHub PR")
	assert.Contains(t, got.Description, "Fix bug")
	assert.Contains(t, got.Description, "octocat")
	assert.Contains(t, got.Description, "Hello world")
}
