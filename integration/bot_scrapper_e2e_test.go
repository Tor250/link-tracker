package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// TestScrapperEndpoints_E2E проверяет основные сценарии взаимодействия с реальным контейнером Scrapper.
func TestScrapperEndpoints_E2E(t *testing.T) {
	ctx := context.Background()

	req := testcontainers.ContainerRequest{
		FromDockerfile: testcontainers.FromDockerfile{
			Context:    "..",
			Dockerfile: "Dockerfile",
			Repo:       "link-tracker-scrapper",
			Tag:        "latest",
		},
		ExposedPorts: []string{"8080/tcp"},
		WaitingFor: wait.ForHTTP("/links?chatId=1").WithPort("8080").WithStatusCodeMatcher(func(status int) bool {
			return status == http.StatusBadRequest || status == http.StatusNotFound || status == http.StatusOK
		}).WithStartupTimeout(120 * time.Second),
	}

	scrapperCtr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	require.NoError(t, err, "failed to start scrapper container")
	defer func() { _ = scrapperCtr.Terminate(ctx) }()

	host, err := scrapperCtr.Host(ctx)
	require.NoError(t, err)
	port, err := scrapperCtr.MappedPort(ctx, "8080")
	require.NoError(t, err)
	baseURL := fmt.Sprintf("http://%s:%s", host, port.Port())

	registerResp, err := http.Post(baseURL+"/tg-chat/1", "application/json", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, registerResp.StatusCode)
	registerResp.Body.Close()

	addBody := `{"link":"https://github.com/test/repo","tags":["test"],"chatId":1}`
	addResp, err := http.Post(baseURL+"/links", "application/json", bytes.NewReader([]byte(addBody)))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, addResp.StatusCode)
	addResp.Body.Close()

	listResp, err := http.Get(baseURL + "/links?chatId=1")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, listResp.StatusCode)
	var links []map[string]interface{}
	err = json.NewDecoder(listResp.Body).Decode(&links)
	listResp.Body.Close()
	require.NoError(t, err)
	assert.NotEmpty(t, links)

	delBody := `{"link":"https://github.com/test/repo","chatId":1}`
	delReq, err := http.NewRequest(http.MethodDelete, baseURL+"/links", bytes.NewReader([]byte(delBody)))
	require.NoError(t, err)
	delReq.Header.Set("Content-Type", "application/json")
	delResp, err := http.DefaultClient.Do(delReq)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, delResp.StatusCode)
	delResp.Body.Close()

	afterResp, err := http.Get(baseURL + "/links?chatId=1")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, afterResp.StatusCode)
	var afterLinks []map[string]interface{}
	err = json.NewDecoder(afterResp.Body).Decode(&afterLinks)
	afterResp.Body.Close()
	require.NoError(t, err)
	assert.Empty(t, afterLinks)
}
