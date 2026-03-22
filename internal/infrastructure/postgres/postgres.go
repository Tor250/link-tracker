package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	migrate "github.com/golang-migrate/migrate/v4"
	// Регистрируем драйвер postgres для golang-migrate.
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	// Регистрируем драйвер pgx для database/sql.
	_ "github.com/jackc/pgx/v5/stdlib"

	"link-tracker/migrations"
)

const (
	pingTimeout      = 10 * time.Second
	retryPingTimeout = 2 * time.Second
	retryPingDelay   = 250 * time.Millisecond
)

// Open создаёт подключение к PostgreSQL и проверяет, что оно доступно.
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

// Migrate применяет SQL-миграции из встроенного каталога migrations/ с помощью golang-migrate.
func Migrate(dsn string) error {
	source, sourceErr := iofs.New(migrations.FS, ".")
	if sourceErr != nil {
		return fmt.Errorf("create migration source: %w", sourceErr)
	}

	m, migrateErr := migrate.NewWithSourceInstance("iofs", source, dsn)
	if migrateErr != nil {
		return fmt.Errorf("create migrator: %w", migrateErr)
	}
	defer func() {
		_, _ = m.Close()
	}()

	if upErr := m.Up(); upErr != nil && !errors.Is(upErr, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", upErr)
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
