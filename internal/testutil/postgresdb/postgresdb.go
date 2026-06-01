package postgresdb

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	// Регистрируем драйвер pgx для database/sql в тестовых хелперах.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	postgresImage    = "docker.io/library/postgres:16-alpine"
	dbName           = "link_tracker"
	dbUser           = "postgres"
	dbPassword       = "postgres"
	startupWait      = 120 * time.Second
	startRetryWait   = 2 * time.Second
	startMaxAttempts = 3
	pingTimeout      = 30 * time.Second
	retryPingTimeout = 2 * time.Second
	retryPingDelay   = 250 * time.Millisecond
)

func postgresImageRef() string {
	if image := os.Getenv("POSTGRES_IMAGE"); image != "" {
		return image
	}
	return postgresImage
}

func postgresAlwaysPull() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("POSTGRES_ALWAYS_PULL")), "true")
}

func Start(ctx context.Context) (dsn string, cleanup func(context.Context) error, err error) {
	container, host, port, err := startContainer(ctx, nil, nil)
	if err != nil {
		return "", nil, err
	}

	dsn = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", dbUser, dbPassword, host, port, dbName)
	return dsn, func(ctx context.Context) error { return container.Terminate(ctx) }, nil
}

func StartInNetwork(ctx context.Context, networkName, alias string) (hostDSN string, networkDSN string, cleanup func(context.Context) error, err error) {
	container, host, port, err := startContainer(ctx, []string{networkName}, map[string][]string{networkName: {alias}})
	if err != nil {
		return "", "", nil, err
	}

	hostDSN = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", dbUser, dbPassword, host, port, dbName)
	networkDSN = fmt.Sprintf("postgres://%s:%s@%s:5432/%s?sslmode=disable", dbUser, dbPassword, alias, dbName)
	return hostDSN, networkDSN, func(ctx context.Context) error { return container.Terminate(ctx) }, nil
}

func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	if pingErr := pingWithRetry(ctx, db, pingTimeout); pingErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", pingErr)
	}
	return db, nil
}

func pingWithRetry(ctx context.Context, db *sql.DB, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		pingCtx, cancel := context.WithTimeout(ctx, retryPingTimeout)
		pingErr := db.PingContext(pingCtx)
		cancel()
		if pingErr == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("ping postgres: %w", pingErr)
		}
		time.Sleep(retryPingDelay)
	}
}

func startContainer(ctx context.Context, networks []string, aliases map[string][]string) (testcontainers.Container, string, string, error) {
	req := testcontainers.ContainerRequest{
		Image:           postgresImageRef(),
		ExposedPorts:    []string{"5432/tcp"},
		AlwaysPullImage: postgresAlwaysPull(),
		Env: map[string]string{
			"POSTGRES_DB":       dbName,
			"POSTGRES_USER":     dbUser,
			"POSTGRES_PASSWORD": dbPassword,
		},
		WaitingFor: wait.ForAll(
			wait.ForLog("database system is ready to accept connections"),
			wait.ForListeningPort("5432/tcp"),
		).WithDeadline(startupWait),
	}
	if len(networks) > 0 {
		req.Networks = networks
		req.NetworkAliases = aliases
	}

	var container testcontainers.Container
	var err error
	for attempt := 1; attempt <= startMaxAttempts; attempt++ {
		container, err = testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
			ContainerRequest: req,
			Started:          true,
		})
		if err == nil {
			break
		}
		if attempt == startMaxAttempts {
			return nil, "", "", fmt.Errorf("start postgres container after %d attempts: %w", startMaxAttempts, err)
		}
		select {
		case <-ctx.Done():
			return nil, "", "", fmt.Errorf("start postgres container canceled: %w", ctx.Err())
		case <-time.After(startRetryWait):
		}
	}

	host, err := container.Host(ctx)
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, "", "", fmt.Errorf("get postgres host: %w", err)
	}
	port, err := container.MappedPort(ctx, "5432")
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, "", "", fmt.Errorf("get postgres port: %w", err)
	}

	return container, host, port.Port(), nil
}
