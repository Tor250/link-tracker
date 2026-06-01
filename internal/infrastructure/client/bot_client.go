package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"link-tracker/internal/domain"
	"net/http"
)

type BotClient struct {
	httpClient HTTPDoer
	baseURL    string
}

func NewBotClient(baseURL string, httpClient HTTPDoer) *BotClient {
	if httpClient == nil {
		httpClient = newHTTPClient()
	}
	return &BotClient{
		httpClient: httpClient,
		baseURL:    baseURL,
	}
}

func (c *BotClient) Notify(ctx context.Context, update domain.LinkUpdate) error {
	body, err := json.Marshal(update)
	if err != nil {
		return fmt.Errorf("marshal update: %w", err)
	}

	url := fmt.Sprintf("%s/updates", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(RequestSourceHeader, "scrapper")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bot returned status %d", resp.StatusCode)
	}

	return nil
}
