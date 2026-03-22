package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	// pgx registers the database/sql driver.
	_ "github.com/jackc/pgx/v5/stdlib"

	"link-tracker/migrations"
)

const (
	openTimeout      = 10 * time.Second
	migrationTimeout = 2 * time.Minute
	pingTimeout      = 10 * time.Second
	retryPingTimeout = 2 * time.Second
	retryPingDelay   = 250 * time.Millisecond
)

// Open creates a PostgreSQL connection and verifies it is reachable.
func Open(dsn string) (*sql.DB, error) {
	db, openErr := sql.Open("pgx", dsn)
	if openErr != nil {
		return nil, fmt.Errorf("open postgres: %w", openErr)
	}

	if pingErr := pingWithRetry(context.Background(), db, pingTimeout); pingErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", pingErr)
	}

	return db, nil
}

// Migrate applies embedded SQL migrations to the database.
func Migrate(db *sql.DB) error {
	data, readErr := migrations.FS.ReadFile("0001_initial.up.sql")
	if readErr != nil {
		return fmt.Errorf("read migration file: %w", readErr)
	}

	stmts := splitSQLStatements(string(data))
	if len(stmts) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	for _, stmt := range stmts {
		if _, execErr := tx.ExecContext(ctx, stmt); execErr != nil {
			return fmt.Errorf("apply migration statement: %w", execErr)
		}
	}

	if commitErr := tx.Commit(); commitErr != nil {
		return fmt.Errorf("commit migrations: %w", commitErr)
	}
	return nil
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

func splitSQLStatements(script string) []string {
	parts := strings.Split(script, ";")
	statements := make([]string, 0, len(parts))
	for _, part := range parts {
		stmt := strings.TrimSpace(part)
		if stmt == "" {
			continue
		}
		statements = append(statements, stmt)
	}
	return statements
}
