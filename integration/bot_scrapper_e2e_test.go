//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"link-tracker/internal/testutil/postgresdb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestScrapperEndpoints_E2E(t *testing.T) {
	ctx := context.Background()
	containerNetwork, networkErr := network.New(ctx)
	require.NoError(t, networkErr)
	defer func() {
		_ = containerNetwork.Remove(ctx)
	}()

	hostDSN, networkDSN, cleanupPostgres, err := postgresdb.StartInNetwork(ctx, containerNetwork.Name, "postgres")
	require.NoError(t, err)
	defer func() {
		_ = cleanupPostgres(ctx)
	}()

	scrapperCtr := startScrapperContainer(ctx, t, containerNetwork.Name, networkDSN)
	defer func() {
		_ = scrapperCtr.Terminate(ctx)
	}()

	host, err := scrapperCtr.Host(ctx)
	require.NoError(t, err)
	port, err := scrapperCtr.MappedPort(ctx, "8080")
	require.NoError(t, err)
	baseURL := fmt.Sprintf("http://%s:%s", host, port.Port())

	db, err := postgresdb.Open(ctx, hostDSN)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	registerResp, err := http.Post(baseURL+"/tg-chat/1", "application/json", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, registerResp.StatusCode)
	require.NoError(t, registerResp.Body.Close())

	addBody := `{"link":"https://github.com/test/repo","tags":["test"],"chatId":1}`
	addResp, err := http.Post(baseURL+"/links", "application/json", bytes.NewReader([]byte(addBody)))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, addResp.StatusCode)
	require.NoError(t, addResp.Body.Close())

	assertDatabaseState(t, db, 1, 1)

	listResp, err := http.Get(baseURL + "/links?chatId=1")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, listResp.StatusCode)
	var links []map[string]interface{}
	err = json.NewDecoder(listResp.Body).Decode(&links)
	require.NoError(t, err)
	require.NoError(t, listResp.Body.Close())
	assert.NotEmpty(t, links)

	delBody := `{"link":"https://github.com/test/repo","chatId":1}`
	delReq, err := http.NewRequest(http.MethodDelete, baseURL+"/links", bytes.NewReader([]byte(delBody)))
	require.NoError(t, err)
	delReq.Header.Set("Content-Type", "application/json")
	delResp, err := http.DefaultClient.Do(delReq)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, delResp.StatusCode)
	require.NoError(t, delResp.Body.Close())

	assertDatabaseState(t, db, 0, 0)

	afterResp, err := http.Get(baseURL + "/links?chatId=1")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, afterResp.StatusCode)
	var afterLinks []map[string]interface{}
	err = json.NewDecoder(afterResp.Body).Decode(&afterLinks)
	require.NoError(t, err)
	require.NoError(t, afterResp.Body.Close())
	assert.Empty(t, afterLinks)
}

func startScrapperContainer(ctx context.Context, t *testing.T, networkName, databaseURL string) testcontainers.Container {
	t.Helper()

	req := testcontainers.ContainerRequest{
		FromDockerfile: testcontainers.FromDockerfile{
			Context:    "..",
			Dockerfile: "Dockerfile",
		},
		Env: map[string]string{
			"DATABASE_URL":       databaseURL,
			"ACCESS_TYPE":        "sql",
			"SCRAPPER_HTTP_ADDR": ":8080",
			"SCRAPPER_GRPC_ADDR": ":8090",
			"BOT_TRANSPORT":      "http",
			"VALKEY_ENABLED":     "false",
		},
		ExposedPorts: []string{"8080/tcp"},
		Networks:     []string{networkName},
		WaitingFor: wait.ForAll(
			wait.ForHTTP("/links?chatId=1").WithPort("8080").WithStatusCodeMatcher(func(status int) bool {
				return status == http.StatusBadRequest || status == http.StatusNotFound || status == http.StatusOK
			}),
			wait.ForListeningPort("8080/tcp"),
		).WithDeadline(180 * time.Second),
	}

	ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: req, Started: true})
	require.NoError(t, err)
	return ctr
}

func assertDatabaseState(t *testing.T, db *sql.DB, subscriptionsCount, linksCount int) {
	t.Helper()

	var gotSubscriptions int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM subscriptions").Scan(&gotSubscriptions))
	assert.Equal(t, subscriptionsCount, gotSubscriptions)

	var gotLinks int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM links").Scan(&gotLinks))
	assert.Equal(t, linksCount, gotLinks)
}
