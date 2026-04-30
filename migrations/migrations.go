package migrations

import "embed"

// FS содержит SQL-миграции базы данных.
//
//go:embed *.sql
var FS embed.FS
