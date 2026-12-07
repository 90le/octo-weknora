package datasource

import (
	"context"
	"sync"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// GitHubPlanRecoverer retires GitHub document plans that no worker owns any
// more. It is a separate, narrow interface: the main data source repository
// interface has many test doubles across the codebase, and widening it would
// break every one of them for a capability only the sweeper needs.
type GitHubPlanRecoverer interface {
	FailOrphanedGitHubDocumentRuns(
		ctx context.Context, before time.Time, live func(context.Context, string) (bool, error),
	) (int, error)
}

// Stale sync sweep cadence. The sweep is one indexed query that usually finds
// nothing; a five-minute tick bounds recovery latency to one interval past the
// activity window without adding noticeable database load. It matches the
// knowledge housekeeping cadence so operators only watch one rhythm.
const staleSyncSweepInterval = 5 * time.Minute

// StaleSyncSweeper periodically fails running sync logs that can no longer
// belong to a live attempt. Without it, a row orphaned by a crash, a panic or a
// lost queue task keeps its data source out of every scheduled sync (the
// scheduler skips sources with HasRunningSync) until the next restart.
//
// It also retires orphaned GitHub document plans. Those live in a second table
// whose rows the planner only supersedes when the plan's selection changes, so
// an interrupted plan would otherwise stay "running" indefinitely and every
// release drain query would keep counting it.
type StaleSyncSweeper struct {
	repo      interfaces.SyncLogRepository
	probe     interfaces.SyncTaskProbe
	githubRun GitHubPlanRecoverer

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewStaleSyncSweeper builds the sweeper. probe may be nil in deployments where
// the queue backend cannot be inspected; recovery then relies on the activity
// window alone.
func NewStaleSyncSweeper(
	repo interfaces.SyncLogRepository,
	probe interfaces.SyncTaskProbe,
	githubRun GitHubPlanRecoverer,
) *StaleSyncSweeper {
	return &StaleSyncSweeper{repo: repo, probe: probe, githubRun: githubRun}
}

// Start begins the periodic sweep. Idempotent: a second call is a no-op.
func (s *StaleSyncSweeper) Start(ctx context.Context) {
	if s == nil || s.repo == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	s.cancel = cancel
	s.done = done

	go func() {
		defer close(done)
		ticker := time.NewTicker(staleSyncSweepInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				s.SweepOnce(runCtx)
			}
		}
	}()
	logger.Infof(ctx, "[SyncSweep] stale running sync sweep started (interval=%s, window=%s)",
		staleSyncSweepInterval, types.DataSourceSyncStaleWindow)
}

// Stop halts the periodic sweep and waits for an in-flight pass.
func (s *StaleSyncSweeper) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.cancel, s.done = nil, nil
	s.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
}

// SweepOnce runs one recovery pass and returns how many rows it failed. The
// window is re-derived on every pass so a long-lived process keeps using the
// same rule as startup recovery.
func (s *StaleSyncSweeper) SweepOnce(ctx context.Context) int {
	if s == nil || s.repo == nil {
		return 0
	}
	cutoff := time.Now().Add(-types.DataSourceSyncStaleWindow)
	recovered := RecoverStaleRunningSyncLogs(ctx, s.repo, s.probe, &cutoff, StaleSyncSweepMessage)
	if recovered > 0 {
		logger.Infof(ctx, "[SyncSweep] recovered %d stale running sync log(s) (window=%s)",
			recovered, types.DataSourceSyncStaleWindow)
	}
	if s.githubRun != nil {
		// GitHub plans need their own window: their worker lease is far shorter
		// than a sync-log lease, and one plan covers a bounded chunk, so waiting
		// the sync window would leave an interrupted plan visible for hours.
		planCutoff := time.Now().Add(-types.GitHubDocumentPlanStaleWindow)
		var live func(context.Context, string) (bool, error)
		if s.probe != nil {
			live = s.probe.HasLiveSyncTask
		}
		retired, err := s.githubRun.FailOrphanedGitHubDocumentRuns(ctx, planCutoff, live)
		if err != nil {
			logger.Warnf(ctx, "[SyncSweep] retiring orphaned GitHub document plans failed: %v", err)
		} else if retired > 0 {
			logger.Infof(ctx, "[SyncSweep] retired %d orphaned GitHub document plan(s)", retired)
		}
	}
	return recovered
}
