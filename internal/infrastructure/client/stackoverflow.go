package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type StackOverflowClient struct {
	httpClient *http.Client
	baseURL    string
}

type stackOverflowResponse struct {
	Items []struct {
		LastActivityDate int64 `json:"last_activity_date"`
	} `json:"items"`
}

func NewStackOverflowClient(httpClient *http.Client) *StackOverflowClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPClientTimeout}
	}
	return &StackOverflowClient{
		httpClient: httpClient,
		baseURL:    "https://api.stackexchange.com/2.3",
	}
}

func (c *StackOverflowClient) SetBaseURL(url string) {
	c.baseURL = url
}

func (c *StackOverflowClient) GetLastUpdated(ctx context.Context, questionID string) (time.Time, error) {
	urlStr := fmt.Sprintf("%s/questions/%s?site=stackoverflow", c.baseURL, url.PathEscape(questionID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return time.Time{}, fmt.Errorf("create request: %w", err)
	}

	resp, respErr := c.httpClient.Do(req)
	if respErr != nil {
		return time.Time{}, fmt.Errorf("do request: %w", respErr)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return time.Time{}, fmt.Errorf("stackoverflow api returned status %d", resp.StatusCode)
	}

	var data stackOverflowResponse
	if decodeErr := json.NewDecoder(resp.Body).Decode(&data); decodeErr != nil {
		return time.Time{}, fmt.Errorf("decode response: %w", decodeErr)
	}

	if len(data.Items) == 0 {
		return time.Time{}, errors.New("no items in response")
	}

	return time.Unix(data.Items[0].LastActivityDate, 0), nil
}
