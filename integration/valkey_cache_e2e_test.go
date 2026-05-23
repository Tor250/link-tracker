//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"link-tracker/internal/testutil/postgresdb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestValkeyCache_E2E(t *testing.T) {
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

	valkeyAddrs := startValkeyCluster(ctx, t, containerNetwork.Name)

	scrapperCtr := startScrapperContainerWithValkey(ctx, t, containerNetwork.Name, networkDSN, valkeyAddrs)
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

	chatID := int64(123)
	chatIDStr := strconv.FormatInt(chatID, 10)

	resp, err := http.Post(baseURL+"/tg-chat/"+chatIDStr, "application/json", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	addReq := map[string]interface{}{
		"link":   "https://example.com",
		"chatId": chatID,
	}
	body, _ := json.Marshal(addReq)
	resp, err = http.Post(baseURL+"/links", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	req, err := http.NewRequest(http.MethodGet, baseURL+"/list", nil)
	require.NoError(t, err)
	req.Header.Set("Tg-Chat-Id", chatIDStr)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var links1 []map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&links1))
	resp.Body.Close()
	assert.Len(t, links1, 1)

	req, err = http.NewRequest(http.MethodGet, baseURL+"/list", nil)
	require.NoError(t, err)
	req.Header.Set("Tg-Chat-Id", chatIDStr)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var links2 []map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&links2))
	resp.Body.Close()
	assert.Equal(t, links1, links2)

	addReq2 := map[string]interface{}{
		"link":   "https://example2.com",
		"chatId": chatID,
	}
	body, _ = json.Marshal(addReq2)
	resp, err = http.Post(baseURL+"/links", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	req, err = http.NewRequest(http.MethodGet, baseURL+"/list", nil)
	require.NoError(t, err)
	req.Header.Set("Tg-Chat-Id", chatIDStr)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var links3 []map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&links3))
	resp.Body.Close()
	assert.Len(t, links3, 2)
}

type valkeyNode struct {
	name         string
	container    testcontainers.Container
	internalAddr string
}

func startValkeyCluster(ctx context.Context, t *testing.T, networkName string) string {
	t.Helper()

	nodes := make([]valkeyNode, 3)
	for i := range 3 {
		nodeName := fmt.Sprintf("valkey-%d", i+1)
		req := testcontainers.ContainerRequest{
			Image:    valkeyImage(),
			Networks: []string{networkName},
			NetworkAliases: map[string][]string{
				networkName: {nodeName},
			},
			Cmd: []string{
				"valkey-server",
				"--cluster-enabled", "yes",
				"--cluster-config-file", "/data/nodes.conf",
				"--cluster-node-timeout", "5000",
				"--appendonly", "yes",
				"--port", "6379",
				"--bind", "0.0.0.0",
				"--protected-mode", "no",
			},
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor: wait.ForAll(
				wait.ForListeningPort("6379/tcp"),
				wait.ForExec([]string{"valkey-cli", "ping"}).WithStartupTimeout(60*time.Second),
			),
		}
		ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
			ContainerRequest: req,
			Started:          true,
		})
		require.NoError(t, err)

		nodes[i] = valkeyNode{
			name:         nodeName,
			container:    ctr,
			internalAddr: fmt.Sprintf("%s:6379", nodeName),
		}
	}

	// Wait for all nodes to be ready
	time.Sleep(3 * time.Second)

	nodeNames := make([]string, 3)
	for i, n := range nodes {
		nodeNames[i] = n.internalAddr
	}

	// Create cluster
	cmd := []string{
		"sh", "-c",
		fmt.Sprintf("echo 'yes' | valkey-cli --cluster create %s --cluster-replicas 0",
			fmt.Sprintf("%s %s %s", nodeNames[0], nodeNames[1], nodeNames[2])),
	}

	exitCode, _, err := nodes[0].container.Exec(ctx, cmd)
	require.NoError(t, err)
	require.Equal(t, 0, exitCode, "cluster creation failed")

	// Wait for cluster to stabilize
	time.Sleep(5 * time.Second)

	t.Cleanup(func() {
		for _, n := range nodes {
			_ = n.container.Terminate(ctx)
		}
	})

	return fmt.Sprintf("%s,%s,%s", nodeNames[0], nodeNames[1], nodeNames[2])
}

func startScrapperContainerWithValkey(ctx context.Context, t *testing.T, networkName, dsn, valkeyAddrs string) testcontainers.Container {
	env := map[string]string{
		"DATABASE_URL":       dsn,
		"ACCESS_TYPE":        "sql",
		"SCRAPPER_HTTP_ADDR": ":8080",
		"SCRAPPER_GRPC_ADDR": ":8090",
		"VALKEY_ADDRS":       valkeyAddrs,
		"VALKEY_ENABLED":     "true",
		"VALKEY_TTL_SECONDS": "300",
	}
	req := testcontainers.ContainerRequest{
		FromDockerfile: testcontainers.FromDockerfile{
			Context:    "..",
			Dockerfile: "Dockerfile",
		},
		Networks:       []string{networkName},
		NetworkAliases: map[string][]string{networkName: {"scrapper"}},
		Env:            env,
		ExposedPorts:   []string{"8080/tcp"},
		WaitingFor: wait.ForAll(
			wait.ForHTTP("/links?chatId=1").WithPort("8080").WithStatusCodeMatcher(func(status int) bool {
				return status == http.StatusBadRequest || status == http.StatusNotFound || status == http.StatusOK
			}),
			wait.ForListeningPort("8080/tcp"),
		).WithDeadline(180 * time.Second),
	}
	ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	require.NoError(t, err)
	return ctr
}
