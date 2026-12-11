package service

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/database"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func openMigratedSQLiteForServiceUTCTests(t *testing.T) *gorm.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "service_utc.db")
	require.NoError(t, database.RunMigrationsWithOptions("sqlite3://unused", database.MigrationOptions{
		SQLiteDBPath: dbPath,
	}))
	db, err := database.OpenSQLite(dbPath, &gorm.Config{
		NowFunc: func() time.Time { return time.Now().UTC() },
		Logger:  gormlogger.Default.LogMode(gormlogger.Silent),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.CloseDB(db) })
	return db
}

func envWithTZ(tz string) []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "TZ=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "TZ="+tz)
}

func TestServicesSQLiteUTCConsistencyUnderAsiaShanghai(t *testing.T) {
	// On UTC CI runners, re-exec this test binary with TZ=Asia/Shanghai so
	// process-local time.Local initializes to +08:00 without racing background
	// goroutines that call time.Now() under -race.
	if _, offset := time.Now().Zone(); offset == 0 {
		if os.Getenv("TZ") == "Asia/Shanghai" {
			t.Skip("system does not support changing the local timezone via TZ")
		}
		exe, err := os.Executable()
		require.NoError(t, err)
		cmd := exec.Command(exe, "-test.v", "-test.run=^TestServicesSQLiteUTCConsistencyUnderAsiaShanghai$")
		cmd.Env = envWithTZ("Asia/Shanghai")
		out, err := cmd.CombinedOutput()
		require.NoErrorf(t, err, "re-exec under TZ=Asia/Shanghai failed:\n%s", string(out))
		return
	}

	ctx := context.Background()
	db := openMigratedSQLiteForServiceUTCTests(t)

	require.NoError(t, db.Exec(
		`INSERT INTO tenants (id, name, business) VALUES (1, 'svc-utc-tenant', 'test')`,
	).Error)

	t.Run("HousekeepingService does not prematurely fail fresh UTC summary in +08:00", func(t *testing.T) {
		doc := &types.Knowledge{
			ID:               "doc-hk-utc",
			TenantID:         1,
			KnowledgeBaseID:  "kb-svc-utc",
			Type:             "file",
			Title:            "Fresh Summary Doc",
			FileName:         "summary.md",
			ParseStatus:      types.ParseStatusCompleted,
			SummaryStatus:    types.SummaryStatusProcessing,
			EnableStatus:     "enabled",
			EmbeddingModelID: "emb-1",
		}
		require.NoError(t, db.Create(doc).Error)

		hk := NewHousekeepingService(db, nil, nil, nil)
		hk.runSweep(ctx)

		var got types.Knowledge
		require.NoError(t, db.Where("id = ?", doc.ID).First(&got).Error)
		require.Equal(
			t,
			types.SummaryStatusProcessing,
			got.SummaryStatus,
			"fresh UTC summary must not be marked failed by Sweep B in Asia/Shanghai",
		)
	})
}
