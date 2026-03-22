package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"link-tracker/internal/domain"
)

type ScrapperHTTPClient struct {
	httpClient *http.Client
	baseURL    string
}

func NewScrapperHTTPClient(baseURL string, httpClient *http.Client) *ScrapperHTTPClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &ScrapperHTTPClient{
		httpClient: httpClient,
		baseURL:    baseURL,
	}
}

func (c *ScrapperHTTPClient) AddLink(linkURL string, tags []string, chatID int64) error {
	body := map[string]interface{}{
		"link":   linkURL,
		"tags":   tags,
		"chatId": chatID,
	}
	return c.post("/links", body)
}

func (c *ScrapperHTTPClient) RemoveLink(linkURL string, chatID int64) error {
	body := map[string]interface{}{
		"link":   linkURL,
		"chatId": chatID,
	}
	return c.delete("/links", body)
}

func (c *ScrapperHTTPClient) ListLinks(chatID int64, tag *string) ([]domain.Link, error) {
	params := url.Values{}
	params.Add("chatId", fmt.Sprintf("%d", chatID))
	if tag != nil {
		params.Add("tag", *tag)
	}

	reqURL := fmt.Sprintf("%s/links?%s", c.baseURL, params.Encode())
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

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

func (c *ScrapperHTTPClient) post(path string, body interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal body: %w", err)
	}

	req, reqErr := http.NewRequest(http.MethodPost, c.baseURL+path, bytes.NewReader(data))
	if reqErr != nil {
		return fmt.Errorf("create request: %w", reqErr)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, respErr := c.httpClient.Do(req)
	if respErr != nil {
		return fmt.Errorf("do request: %w", respErr)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("scrapper returned status %d", resp.StatusCode)
	}
	return nil
}

func (c *ScrapperHTTPClient) delete(path string, body interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal body: %w", err)
	}

	req, reqErr := http.NewRequest(http.MethodDelete, c.baseURL+path, bytes.NewReader(data))
	if reqErr != nil {
		return fmt.Errorf("create request: %w", reqErr)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, respErr := c.httpClient.Do(req)
	if respErr != nil {
		return fmt.Errorf("do request: %w", respErr)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("scrapper returned status %d", resp.StatusCode)
	}
	return nil
}

func (c *ScrapperHTTPClient) RegisterChat(chatID int64) error {
	req, err := http.NewRequest(http.MethodPost,
		fmt.Sprintf("%s/tg-chat/%d", c.baseURL, chatID), nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	resp, respErr := c.httpClient.Do(req)
	if respErr != nil {
		return fmt.Errorf("do request: %w", respErr)
	}
	defer func() { _ = resp.Body.Close() }()

	// 200 - зарегистрирован, 400/500 - реальная ошибка
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusConflict {
		return fmt.Errorf("scrapper returned status %d", resp.StatusCode)
	}
	return nil
}
