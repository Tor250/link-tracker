package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const defaultHTTPClientTimeout = 10 * time.Second

type GitHubClient struct {
	httpClient *http.Client
	baseURL    string
	token      string
}

type gitHubRepoResponse struct {
	UpdatedAt time.Time `json:"updated_at"`
}

func NewGitHubClient(httpClient *http.Client) *GitHubClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPClientTimeout}
	}
	return &GitHubClient{
		httpClient: httpClient,
		baseURL:    "https://api.github.com",
	}
}

func (c *GitHubClient) SetBaseURL(url string) {
	c.baseURL = strings.TrimSpace(url)
}

func (c *GitHubClient) SetToken(token string) {
	c.token = strings.TrimSpace(token)
}

func (c *GitHubClient) GetLastUpdated(ctx context.Context, owner, repo string) (time.Time, error) {
	url := fmt.Sprintf("%s/repos/%s/%s", c.baseURL, owner, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return time.Time{}, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	req.Header.Set("User-Agent", "LinkTracker-Bot")

	if c.token != "" {
		req.Header.Set("Authorization", "token "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return time.Time{}, fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return time.Time{}, fmt.Errorf("github api returned status %d", resp.StatusCode)
	}

	var data gitHubRepoResponse
	if decodeErr := json.NewDecoder(resp.Body).Decode(&data); decodeErr != nil {
		return time.Time{}, fmt.Errorf("decode response: %w", decodeErr)
	}

	return data.UpdatedAt, nil
}
