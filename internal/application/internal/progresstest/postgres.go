// Package progresstest isolates PostgreSQL fixtures shared by document progress tests.
package progresstest

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Postgres accepts both URI and keyword DSNs. Only dedicated test databases
// are allowed, and every connection in the pool uses this test's schema.
func Postgres(t *testing.T, dsn string) *gorm.DB {
	t.Helper()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid disposable PostgreSQL test DSN")
	}
	require.Contains(t, []string{"weknora_task_progress_test", "weknora_test_schedule"}, cfg.Database,
		"use a disposable task-progress database")
	admin := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })
	var database string
	require.NoError(t, admin.QueryRow("SELECT current_database()").Scan(&database))
	require.Equal(t, cfg.Database, database)
	schema := "wiki_progress_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE")
		require.NoError(t, err)
	})
	scoped := cfg.Copy()
	scoped.RuntimeParams["search_path"] = schema
	conn := stdlib.OpenDB(*scoped)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{Logger: logger.Discard})
	require.NoError(t, err)
	var current string
	require.NoError(t, conn.QueryRow("SELECT current_schema()").Scan(&current))
	require.Equal(t, schema, current)
	return db
}
