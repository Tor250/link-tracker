package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"link-tracker/internal/domain"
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

type stackOverflowQuestionResponse struct {
	Items []struct {
		Title string `json:"title"`
	} `json:"items"`
}

type stackOverflowAnswerResponse struct {
	Items []struct {
		Body      string `json:"body"`
		CreatedAt int64  `json:"creation_date"`
		Owner     struct {
			DisplayName string `json:"display_name"`
		} `json:"owner"`
	} `json:"items"`
}

type stackOverflowAnswer struct {
	Body      string
	CreatedAt int64
	Owner     struct {
		DisplayName string
	}
}

func NewStackOverflowClient(httpClient *http.Client) *StackOverflowClient {
	if httpClient == nil {
		httpClient = newHTTPClient()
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

func (c *StackOverflowClient) GetSnapshot(ctx context.Context, questionID string) (domain.LinkUpdate, error) {
	questionTitle, err := c.getQuestionTitle(ctx, questionID)
	if err != nil {
		return domain.LinkUpdate{}, err
	}

	answer, err := c.getLatestAnswer(ctx, questionID)
	if err != nil {
		return domain.LinkUpdate{}, err
	}

	description := fmt.Sprintf("StackOverflow ответ\nТема: %s\nАвтор: %s\nСоздано: %s\nПревью: %s",
		questionTitle,
		answer.Owner.DisplayName,
		time.Unix(answer.CreatedAt, 0).UTC().Format(time.RFC3339),
		truncatePreview(stripHTMLTags(answer.Body), maxPreviewLength),
	)

	return domain.LinkUpdate{Description: description}, nil
}

func (c *StackOverflowClient) getQuestionTitle(ctx context.Context, questionID string) (string, error) {
	urlStr := fmt.Sprintf("%s/questions/%s?site=stackoverflow&filter=withbody", c.baseURL, url.PathEscape(questionID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	resp, respErr := c.httpClient.Do(req)
	if respErr != nil {
		return "", fmt.Errorf("do request: %w", respErr)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("stackoverflow api returned status %d", resp.StatusCode)
	}

	var data stackOverflowQuestionResponse
	if decodeErr := json.NewDecoder(resp.Body).Decode(&data); decodeErr != nil {
		return "", fmt.Errorf("decode response: %w", decodeErr)
	}
	if len(data.Items) == 0 {
		return "", errors.New("no items in response")
	}

	return strings.TrimSpace(data.Items[0].Title), nil
}

func (c *StackOverflowClient) getLatestAnswer(ctx context.Context, questionID string) (stackOverflowAnswer, error) {
	urlStr := fmt.Sprintf("%s/questions/%s/answers?site=stackoverflow&order=desc&sort=activity&filter=withbody", c.baseURL, url.PathEscape(questionID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return stackOverflowAnswer{}, fmt.Errorf("create request: %w", err)
	}

	resp, respErr := c.httpClient.Do(req)
	if respErr != nil {
		return stackOverflowAnswer{}, fmt.Errorf("do request: %w", respErr)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return stackOverflowAnswer{}, fmt.Errorf("stackoverflow api returned status %d", resp.StatusCode)
	}

	var data stackOverflowAnswerResponse
	if decodeErr := json.NewDecoder(resp.Body).Decode(&data); decodeErr != nil {
		return stackOverflowAnswer{}, fmt.Errorf("decode response: %w", decodeErr)
	}
	if len(data.Items) == 0 {
		return stackOverflowAnswer{}, errors.New("no answers in response")
	}

	return stackOverflowAnswer{
		Body:      data.Items[0].Body,
		CreatedAt: data.Items[0].CreatedAt,
		Owner: struct{ DisplayName string }{
			DisplayName: data.Items[0].Owner.DisplayName,
		},
	}, nil
}

func stripHTMLTags(s string) string {
	replacer := strings.NewReplacer(
		"<br>", "\n",
		"<br/>", "\n",
		"<br />", "\n",
		"<p>", "\n",
		"</p>", "\n",
	)
	cleaned := replacer.Replace(s)
	cleaned = regexp.MustCompile(`(?s)<[^>]*>`).ReplaceAllString(cleaned, "")
	cleaned = html.UnescapeString(cleaned)
	return strings.TrimSpace(cleaned)
}
