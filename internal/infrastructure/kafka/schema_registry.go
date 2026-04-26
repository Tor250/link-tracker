package kafka

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const defaultSchemaRegistryTimeout = 10 * time.Second

type SchemaRegistryClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewSchemaRegistryClient(baseURL string, httpClient *http.Client) *SchemaRegistryClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultSchemaRegistryTimeout}
	}
	return &SchemaRegistryClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
	}
}

func (c *SchemaRegistryClient) RegisterSchema(ctx context.Context, subject, schema string) (int, error) {
	endpoint := fmt.Sprintf("%s/subjects/%s-value/versions", c.baseURL, subject)
	requestBody, err := json.Marshal(map[string]string{"schema": schema})
	if err != nil {
		return 0, fmt.Errorf("marshal schema payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(requestBody))
	if err != nil {
		return 0, fmt.Errorf("create schema register request: %w", err)
	}
	req.Header.Set("Content-Type", "application/vnd.schemaregistry.v1+json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("register schema: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("schema registry returned status %d", resp.StatusCode)
	}

	var result struct {
		ID int `json:"id"`
	}
	if decodeErr := json.NewDecoder(resp.Body).Decode(&result); decodeErr != nil {
		return 0, fmt.Errorf("decode schema register response: %w", decodeErr)
	}
	if result.ID == 0 {
		return 0, errors.New("schema registry returned empty schema id")
	}
	return result.ID, nil
}

func (c *SchemaRegistryClient) GetSchemaByID(ctx context.Context, schemaID int) (string, error) {
	endpoint := fmt.Sprintf("%s/schemas/ids/%d", c.baseURL, schemaID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("create get schema request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("get schema: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("schema registry returned status %d", resp.StatusCode)
	}

	var result struct {
		Schema string `json:"schema"`
	}
	if decodeErr := json.NewDecoder(resp.Body).Decode(&result); decodeErr != nil {
		return "", fmt.Errorf("decode schema response: %w", decodeErr)
	}
	if strings.TrimSpace(result.Schema) == "" {
		return "", fmt.Errorf("empty schema for id %d", schemaID)
	}
	return result.Schema, nil
}
