package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"link-tracker/internal/domain"
)

const RequestSourceHeader = "X-Request-Source"

type ScrapperHTTPClient struct {
	httpClient *http.Client
	baseURL    string
}

func NewScrapperHTTPClient(baseURL string, httpClient *http.Client) *ScrapperHTTPClient {
	if httpClient == nil {
		httpClient = newHTTPClient()
	}
	return &ScrapperHTTPClient{
		httpClient: httpClient,
		baseURL:    baseURL,
	}
}

func (c *ScrapperHTTPClient) RegisterChat(ctx context.Context, chatID int64) error {
	reqURL := fmt.Sprintf("%s/tg-chat/%s", c.baseURL, strconv.FormatInt(chatID, 10))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set(RequestSourceHeader, "bot")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusConflict {
		return fmt.Errorf("scrapper returned status %d", resp.StatusCode)
	}
	return nil
}

func (c *ScrapperHTTPClient) AddLink(linkURL string, tags []string, chatID int64) error {
	body := map[string]interface{}{
		"link":   linkURL,
		"tags":   tags,
		"chatId": chatID,
	}
	return c.postWithConflict("/links", body)
}

func (c *ScrapperHTTPClient) RemoveLink(linkURL string, chatID int64) error {
	body := map[string]interface{}{
		"link":   linkURL,
		"chatId": chatID,
	}
	return c.delete("/links", body)
}

func (c *ScrapperHTTPClient) ListLinks(chatID int64, tag *string) ([]domain.Link, error) {
	return c.ListLinksContext(context.Background(), chatID, tag)
}

func (c *ScrapperHTTPClient) ListLinksContext(ctx context.Context, chatID int64, tag *string) ([]domain.Link, error) {
	params := url.Values{}
	params.Add("chatId", strconv.FormatInt(chatID, 10))
	if tag != nil {
		params.Add("tag", *tag)
	}

	reqURL := fmt.Sprintf("%s/links?%s", c.baseURL, params.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set(RequestSourceHeader, "bot")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("scrapper returned status %d", resp.StatusCode)
	}

	var links []domain.Link
	if decodeErr := json.NewDecoder(resp.Body).Decode(&links); decodeErr != nil {
		return nil, fmt.Errorf("decode response: %w", decodeErr)
	}
	return links, nil
}

func (c *ScrapperHTTPClient) postWithConflict(path string, body interface{}) error {
	return c.postWithConflictContext(context.Background(), path, body)
}

func (c *ScrapperHTTPClient) postWithConflictContext(ctx context.Context, path string, body interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(RequestSourceHeader, "bot")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		return domain.ErrLinkAlreadyTracked
	default:
		return fmt.Errorf("scrapper returned status %d", resp.StatusCode)
	}
}

func (c *ScrapperHTTPClient) delete(path string, body interface{}) error {
	return c.deleteContext(context.Background(), path, body)
}

func (c *ScrapperHTTPClient) deleteContext(ctx context.Context, path string, body interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+path, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(RequestSourceHeader, "bot")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("scrapper returned status %d", resp.StatusCode)
	}
	return nil
}
