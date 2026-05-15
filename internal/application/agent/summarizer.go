package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const defaultAISummarizerTimeout = 10 * time.Second
const ellipsisLength = 3

type StubSummarizer struct{}

func (s *StubSummarizer) Summarize(_ context.Context, text string, threshold int) (string, error) {
	text = strings.TrimSpace(text)
	if threshold <= 0 || utf8.RuneCountInString(text) <= threshold {
		return text, nil
	}

	runes := []rune(text)
	if threshold <= ellipsisLength {
		return "...", nil
	}
	return strings.TrimSpace(string(runes[:threshold])) + "...", nil
}

type AISummarizer struct {
	url    string
	token  string
	client *http.Client
}

func NewAISummarizer(url, token string, timeout time.Duration) *AISummarizer {
	if timeout <= 0 {
		timeout = defaultAISummarizerTimeout
	}
	return &AISummarizer{
		url:    strings.TrimSpace(url),
		token:  strings.TrimSpace(token),
		client: &http.Client{Timeout: timeout},
	}
}

func (s *AISummarizer) Summarize(ctx context.Context, text string, _ int) (string, error) {
	if strings.TrimSpace(s.url) == "" {
		return "", errors.New("ai summarizer url is empty")
	}

	requestBody := map[string]any{
		"text":   text,
		"prompt": "Summarize the following update in 2-3 sentences",
	}
	payload, err := json.Marshal(requestBody)
	if err != nil {
		return "", fmt.Errorf("marshal ai request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("send ai request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("ai summarizer status: %d", resp.StatusCode)
	}

	var result map[string]any
	if decodeErr := json.NewDecoder(resp.Body).Decode(&result); decodeErr != nil {
		return "", fmt.Errorf("decode ai response: %w", decodeErr)
	}

	summary := extractSummary(result)
	if strings.TrimSpace(summary) == "" {
		return "", errors.New("ai response does not contain summary")
	}
	return strings.TrimSpace(summary), nil
}

func extractSummary(payload map[string]any) string {
	for _, key := range []string{"summary", "result", "text"} {
		if value, ok := payload[key]; ok {
			if summary, isString := value.(string); isString {
				return summary
			}
		}
	}
	return ""
}
