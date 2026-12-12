package container

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/database"
	"github.com/stretchr/testify/require"
)

func TestInitDatabaseRefusesFailedAutoMigration(t *testing.T) {
	t.Setenv("DB_DRIVER", "sqlite")
	path := filepath.Join(t.TempDir(), "startup.db")
	t.Setenv("DB_PATH", path)
	t.Setenv("AUTO_MIGRATE", "true")
	// Migrations are embedded, so an empty working directory is valid.
	// A malformed history table must still prevent serving an unknown schema.
	seed, err := sql.Open("sqlite3", path)
	require.NoError(t, err)
	_, err = seed.Exec("CREATE TABLE schema_migrations (unexpected_column TEXT)")
	require.NoError(t, seed.Close())
	require.NoError(t, err)

	db, err := initDatabase(nil)
	require.Nil(t, db)
	require.ErrorContains(t, err, "database auto-migration failed; startup refused")
}

func TestInitDatabaseAllowsExternallyManagedSchema(t *testing.T) {
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "external.db"))
	t.Setenv("AUTO_MIGRATE", "false")
	db, err := initDatabase(nil)
	require.NoError(t, err)
	require.NotNil(t, db)
	require.NoError(t, database.CloseDB(db))
}
