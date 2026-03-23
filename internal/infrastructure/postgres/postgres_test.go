//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"testing"

	"link-tracker/internal/infrastructure/postgres"
	"link-tracker/internal/testutil/postgresdb"

	"github.com/stretchr/testify/require"
)

func TestMigrate_AppliesSchemaOnCleanDatabase(t *testing.T) {
	ctx := context.Background()
	dsn, cleanup, err := postgresdb.Start(ctx)
	require.NoError(t, err)
	defer func() {
		_ = cleanup(ctx)
	}()

	db, err := postgres.Open(dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	require.NoError(t, postgres.Migrate(dsn))
	require.NoError(t, postgres.Migrate(dsn))

	for _, table := range []string{"schema_migrations", "users", "links", "subscriptions", "link_tags"} {
		require.True(t, tableExists(t, db, table), "table %s should exist after migration", table)
	}
}

func tableExists(t *testing.T, db *sql.DB, table string) bool {
	t.Helper()

	var exists bool
	require.NoError(t, db.QueryRow("SELECT to_regclass($1) IS NOT NULL", "public."+table).Scan(&exists))
	return exists
}
