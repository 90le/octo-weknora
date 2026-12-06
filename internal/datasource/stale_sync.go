package datasource

import (
	"context"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// StaleSyncSweepMessage is stored on a running sync log the sweep fails. It
// states what was observed, because the row is what operators read when a
// source stops syncing.
const StaleSyncSweepMessage = "Sync interrupted: no activity within the lease window and no live task remained"

// RecoverStaleRunningSyncLogs fails every running sync log that can no longer
// belong to a live attempt, and returns how many rows it changed.
//
// One sync_logs row spans every Asynq retry attempt: the task payload keeps the
// same SyncLogID, a retryable failure deliberately leaves the row running
// (updateSyncRunResult) while refreshing updated_at, and a queued retry may wait
// for the provider's hint before running again. Age alone therefore cannot tell
// an orphan from a healthy retry, so a row is recovered only when BOTH hold:
//
//  1. its activity lease (updated_at, falling back to started_at) is older than
//     before — callers pass now - types.DataSourceSyncStaleWindow, which covers
//     one maximum-duration attempt plus a retry margin; and
//  2. the task backend proves no pending, scheduled, retry or active task is
//     left for that data source.
//
// When no probe is wired, or the probe fails, the row is kept: failing a healthy
// sync is worse than leaving an orphaned row until the next tick. The lease
// condition is re-checked in the write itself (FailRunningSyncLogIfStale), so
// progress recorded after the scan wins.
//
// A nil before recovers every running row without the lease check. That is only
// safe where the previous owner of those rows is known to be gone — startup of a
// process whose in-memory workers died with it.
func RecoverStaleRunningSyncLogs(
	ctx context.Context,
	repo interfaces.SyncLogRepository,
	probe interfaces.SyncTaskProbe,
	before *time.Time,
	reason string,
) int {
	rows, err := repo.FindRunningSyncLogs(ctx, before)
	if err != nil {
		logger.Warnf(ctx, "[SyncSweep] list running sync logs failed: %v", err)
		return 0
	}
	if len(rows) == 0 {
		return 0
	}

	recovered := 0
	keptForQueue := 0
	now := time.Now().UTC()
	for _, row := range rows {
		if row == nil || row.ID == "" {
			continue
		}
		if probe != nil {
			live, probeErr := probe.HasLiveSyncTask(ctx, row.DataSourceID)
			if probeErr != nil {
				logger.Warnf(ctx,
					"[SyncSweep] cannot verify queue state for ds=%s syncLog=%s: %v (deferring)",
					row.DataSourceID, row.ID, probeErr)
				continue
			}
			if live {
				keptForQueue++
				continue
			}
		}
		applied, writeErr := repo.FailRunningSyncLogIfStale(ctx, row.ID, before, reason, now)
		if writeErr != nil {
			logger.Warnf(ctx, "[SyncSweep] fail stale sync log %s failed: %v", row.ID, writeErr)
			continue
		}
		if applied {
			recovered++
		}
	}
	if keptForQueue > 0 {
		logger.Infof(ctx,
			"[SyncSweep] %d running sync log(s) kept: their source still has a queued or active sync task", keptForQueue)
	}
	return recovered
}
