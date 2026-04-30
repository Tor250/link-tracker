package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"link-tracker/internal/domain"
)

type GitHubClient struct {
	httpClient *http.Client
	baseURL    string
	token      string
}

type gitHubRepoResponse struct {
	UpdatedAt time.Time `json:"updated_at"`
}

type gitHubIssueResponse struct {
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	PullRequest *struct{} `json:"pull_request,omitempty"`
}

const maxPreviewLength = 200

func NewGitHubClient(httpClient *http.Client) *GitHubClient {
	if httpClient == nil {
		httpClient = newHTTPClient()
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

func (c *GitHubClient) GetSnapshot(ctx context.Context, owner, repo string) (domain.LinkUpdate, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/issues?state=all&sort=updated&direction=desc&per_page=1", c.baseURL, owner, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return domain.LinkUpdate{}, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	req.Header.Set("User-Agent", "LinkTracker-Bot")

	if c.token != "" {
		req.Header.Set("Authorization", "token "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return domain.LinkUpdate{}, fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return domain.LinkUpdate{}, fmt.Errorf("github api returned status %d", resp.StatusCode)
	}

	var items []gitHubIssueResponse
	if decodeErr := json.NewDecoder(resp.Body).Decode(&items); decodeErr != nil {
		return domain.LinkUpdate{}, fmt.Errorf("decode response: %w", decodeErr)
	}
	if len(items) == 0 {
		return domain.LinkUpdate{}, errors.New("no issues in response")
	}

	item := items[0]
	kind := "Issue"
	if item.PullRequest != nil {
		kind = "PR"
	}
	preview := truncatePreview(item.Body, maxPreviewLength)
	description := fmt.Sprintf("GitHub %s\nТема: %s\nАвтор: %s\nСоздано: %s\nПревью: %s",
		kind,
		item.Title,
		item.User.Login,
		item.CreatedAt.UTC().Format(time.RFC3339),
		preview,
	)

	return domain.LinkUpdate{Description: description}, nil
}

func truncatePreview(text string, limit int) string {
	text = strings.TrimSpace(text)
	if limit <= 0 {
		return text
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}
