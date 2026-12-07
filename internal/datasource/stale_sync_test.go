package datasource

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

// sweeperLogRepo is an in-memory SyncLogRepository for the sweep tests. It
// deliberately models updated_at as the activity lease, the same way the SQL
// repository does.
type sweeperLogRepo struct {
	mu   sync.Mutex
	logs map[string]*types.SyncLog
}

func newSweeperLogRepo() *sweeperLogRepo {
	return &sweeperLogRepo{logs: make(map[string]*types.SyncLog)}
}

func (r *sweeperLogRepo) add(id, dsID, status string, activity time.Time) *types.SyncLog {
	r.mu.Lock()
	defer r.mu.Unlock()
	log := &types.SyncLog{
		ID: id, DataSourceID: dsID, Status: status,
		StartedAt: activity, UpdatedAt: activity,
	}
	r.logs[id] = log
	return log
}

func (r *sweeperLogRepo) Create(context.Context, *types.SyncLog) error { return nil }

func (r *sweeperLogRepo) FindByID(_ context.Context, id string) (*types.SyncLog, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if log, ok := r.logs[id]; ok {
		return log, nil
	}
	return nil, errors.New("not found")
}

func (r *sweeperLogRepo) FindByDataSource(context.Context, string, int, int) ([]*types.SyncLog, error) {
	return nil, nil
}

func (r *sweeperLogRepo) FindLatest(context.Context, string) (*types.SyncLog, error) {
	return nil, nil
}

func (r *sweeperLogRepo) HasRunningSync(context.Context, string) (bool, error) {
	return false, nil
}

func (r *sweeperLogRepo) FindRunningSyncLogs(
	_ context.Context, before *time.Time,
) ([]*types.SyncLog, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var rows []*types.SyncLog
	for _, log := range r.logs {
		if log.Status != types.SyncLogStatusRunning {
			continue
		}
		if before != nil && !log.UpdatedAt.Before(*before) {
			continue
		}
		rows = append(rows, log)
	}
	return rows, nil
}

func (r *sweeperLogRepo) FailRunningSyncLogIfStale(
	_ context.Context, id string, before *time.Time, message string, finishedAt time.Time,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	log, ok := r.logs[id]
	if !ok || log.Status != types.SyncLogStatusRunning {
		return false, nil
	}
	if before != nil && !log.UpdatedAt.Before(*before) {
		return false, nil
	}
	log.Status = types.SyncLogStatusFailed
	log.ErrorMessage = message
	log.FinishedAt = &finishedAt
	log.UpdatedAt = finishedAt
	return true, nil
}

func (r *sweeperLogRepo) Update(context.Context, *types.SyncLog) error { return nil }
func (r *sweeperLogRepo) UpdateResult(context.Context, *types.SyncLog) error {
	return nil
}

func (r *sweeperLogRepo) UpdateResultIfRunning(context.Context, *types.SyncLog) (bool, error) {
	return false, nil
}
func (r *sweeperLogRepo) CancelPendingByDataSource(context.Context, string) error { return nil }
func (r *sweeperLogRepo) CleanupOldLogs(context.Context, int) error               { return nil }

func (r *sweeperLogRepo) status(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.logs[id].Status
}

func (r *sweeperLogRepo) message(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.logs[id].ErrorMessage
}

// sweeperProbe reports a live task per data source and can fail on demand.
type sweeperProbe struct {
	mu    sync.Mutex
	live  map[string]bool
	err   error
	calls map[string]int
}

func newSweeperProbe(live ...string) *sweeperProbe {
	p := &sweeperProbe{live: make(map[string]bool), calls: make(map[string]int)}
	for _, dsID := range live {
		p.live[dsID] = true
	}
	return p
}

func (p *sweeperProbe) HasLiveSyncTask(_ context.Context, dsID string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls[dsID]++
	if p.err != nil {
		return false, p.err
	}
	return p.live[dsID], nil
}

func staleActivity() time.Time {
	return time.Now().Add(-types.DataSourceSyncStaleWindow - time.Minute)
}

func TestRecoverStaleRunningSyncLogsRecoversOrphanedRow(t *testing.T) {
	repo := newSweeperLogRepo()
	repo.add("log-orphan", "ds-1", types.SyncLogStatusRunning, staleActivity())
	before := time.Now().Add(-types.DataSourceSyncStaleWindow)

	recovered := RecoverStaleRunningSyncLogs(
		context.Background(), repo, newSweeperProbe(), &before, StaleSyncSweepMessage)

	if recovered != 1 {
		t.Fatalf("recovered = %d, want 1", recovered)
	}
	if got := repo.status("log-orphan"); got != types.SyncLogStatusFailed {
		t.Fatalf("status = %q, want failed", got)
	}
	if got := repo.message("log-orphan"); got != StaleSyncSweepMessage {
		t.Fatalf("message = %q, want the sweep message", got)
	}
}

func TestRecoverStaleRunningSyncLogsKeepsRowWithLiveTask(t *testing.T) {
	repo := newSweeperLogRepo()
	repo.add("log-retrying", "ds-retrying", types.SyncLogStatusRunning, staleActivity())
	before := time.Now().Add(-types.DataSourceSyncStaleWindow)

	// A queued retry can outlive the activity window (up to the provider's
	// hint), so queue liveness wins over the lease.
	recovered := RecoverStaleRunningSyncLogs(
		context.Background(), repo, newSweeperProbe("ds-retrying"), &before, StaleSyncSweepMessage)

	if recovered != 0 {
		t.Fatalf("recovered = %d, want 0 while a queued retry exists", recovered)
	}
	if got := repo.status("log-retrying"); got != types.SyncLogStatusRunning {
		t.Fatalf("status = %q, want running", got)
	}
}

func TestRecoverStaleRunningSyncLogsKeepsRowInsideLease(t *testing.T) {
	repo := newSweeperLogRepo()
	repo.add("log-fresh", "ds-fresh", types.SyncLogStatusRunning, time.Now())
	before := time.Now().Add(-types.DataSourceSyncStaleWindow)

	recovered := RecoverStaleRunningSyncLogs(
		context.Background(), repo, newSweeperProbe(), &before, StaleSyncSweepMessage)

	if recovered != 0 {
		t.Fatalf("recovered = %d, want 0 inside the lease", recovered)
	}
	if got := repo.status("log-fresh"); got != types.SyncLogStatusRunning {
		t.Fatalf("status = %q, want running", got)
	}
}

func TestRecoverStaleRunningSyncLogsDefersWhenProbeFails(t *testing.T) {
	repo := newSweeperLogRepo()
	repo.add("log-unknown", "ds-unknown", types.SyncLogStatusRunning, staleActivity())
	probe := newSweeperProbe()
	probe.err = errors.New("redis unavailable")
	before := time.Now().Add(-types.DataSourceSyncStaleWindow)

	recovered := RecoverStaleRunningSyncLogs(
		context.Background(), repo, probe, &before, StaleSyncSweepMessage)

	if recovered != 0 {
		t.Fatalf("recovered = %d, want 0 when queue state cannot be read", recovered)
	}
	if got := repo.status("log-unknown"); got != types.SyncLogStatusRunning {
		t.Fatalf("status = %q, want running when the probe fails", got)
	}
}

// A nil probe is startup recovery: the previous owner is gone, so the lease is
// the only evidence available. It must still honour the lease.
func TestRecoverStaleRunningSyncLogsWithoutProbeStillHonoursLease(t *testing.T) {
	repo := newSweeperLogRepo()
	repo.add("log-old", "ds-old", types.SyncLogStatusRunning, staleActivity())
	repo.add("log-new", "ds-new", types.SyncLogStatusRunning, time.Now())
	before := time.Now().Add(-types.DataSourceSyncStaleWindow)

	recovered := RecoverStaleRunningSyncLogs(
		context.Background(), repo, nil, &before, StaleSyncSweepMessage)

	if recovered != 1 {
		t.Fatalf("recovered = %d, want 1", recovered)
	}
	if got := repo.status("log-old"); got != types.SyncLogStatusFailed {
		t.Fatalf("old row status = %q, want failed", got)
	}
	if got := repo.status("log-new"); got != types.SyncLogStatusRunning {
		t.Fatalf("fresh row status = %q, want running", got)
	}
}

// Startup of a Lite process knows its in-memory workers died, so it passes no
// cutoff and every running row is orphaned.
func TestRecoverStaleRunningSyncLogsWithoutCutoffRecoversEverything(t *testing.T) {
	repo := newSweeperLogRepo()
	repo.add("log-just-now", "ds-1", types.SyncLogStatusRunning, time.Now())

	recovered := RecoverStaleRunningSyncLogs(
		context.Background(), repo, nil, nil, "startup recovery")

	if recovered != 1 {
		t.Fatalf("recovered = %d, want 1", recovered)
	}
	if got := repo.status("log-just-now"); got != types.SyncLogStatusFailed {
		t.Fatalf("status = %q, want failed", got)
	}
}

func TestRecoverStaleRunningSyncLogsIgnoresTerminalRows(t *testing.T) {
	repo := newSweeperLogRepo()
	repo.add("log-done", "ds-1", types.SyncLogStatusSuccess, staleActivity())
	repo.add("log-failed", "ds-2", types.SyncLogStatusFailed, staleActivity())
	before := time.Now().Add(-types.DataSourceSyncStaleWindow)

	recovered := RecoverStaleRunningSyncLogs(
		context.Background(), repo, newSweeperProbe(), &before, StaleSyncSweepMessage)

	if recovered != 0 {
		t.Fatalf("recovered = %d, want 0 for terminal rows", recovered)
	}
}

func TestRecoverStaleRunningSyncLogsMixedRows(t *testing.T) {
	for _, tc := range []struct {
		name        string
		status      string
		activity    time.Time
		liveTask    bool
		wantStatus  string
		wantRecover int
	}{
		{"stale and orphaned", types.SyncLogStatusRunning, staleActivity(), false, types.SyncLogStatusFailed, 1},
		{"stale but queued", types.SyncLogStatusRunning, staleActivity(), true, types.SyncLogStatusRunning, 0},
		{"fresh and executing", types.SyncLogStatusRunning, time.Now(), false, types.SyncLogStatusRunning, 0},
		{"already terminal", types.SyncLogStatusSuccess, staleActivity(), false, types.SyncLogStatusSuccess, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newSweeperLogRepo()
			repo.add("log-1", "ds-1", tc.status, tc.activity)
			probe := newSweeperProbe()
			if tc.liveTask {
				probe = newSweeperProbe("ds-1")
			}
			before := time.Now().Add(-types.DataSourceSyncStaleWindow)

			recovered := RecoverStaleRunningSyncLogs(
				context.Background(), repo, probe, &before, StaleSyncSweepMessage)

			if recovered != tc.wantRecover {
				t.Fatalf("recovered = %d, want %d", recovered, tc.wantRecover)
			}
			if got := repo.status("log-1"); got != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got, tc.wantStatus)
			}
		})
	}
}

// The write re-checks the lease, so progress recorded after the candidate scan
// keeps the run alive.
func TestFailRunningSyncLogIfStaleRechecksLease(t *testing.T) {
	repo := newSweeperLogRepo()
	log := repo.add("log-raced", "ds-1", types.SyncLogStatusRunning, staleActivity())
	before := time.Now().Add(-types.DataSourceSyncStaleWindow)

	// Simulate the worker checkpointing after the row was selected.
	repo.mu.Lock()
	log.UpdatedAt = time.Now()
	repo.mu.Unlock()

	applied, err := repo.FailRunningSyncLogIfStale(
		context.Background(), "log-raced", &before, "stale", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if applied {
		t.Fatal("FailRunningSyncLogIfStale applied to a row that is active again")
	}
}

func TestStaleSyncSweeperSweepOnceUsesSharedWindow(t *testing.T) {
	repo := newSweeperLogRepo()
	repo.add("log-old", "ds-old", types.SyncLogStatusRunning, staleActivity())
	// Just inside the window: the sweep must leave it alone.
	repo.add("log-inside", "ds-inside", types.SyncLogStatusRunning,
		time.Now().Add(-types.DataSourceSyncStaleWindow+time.Minute))

	sweeper := NewStaleSyncSweeper(repo, newSweeperProbe(), nil)
	if recovered := sweeper.SweepOnce(context.Background()); recovered != 1 {
		t.Fatalf("SweepOnce recovered %d, want 1", recovered)
	}
	if got := repo.status("log-old"); got != types.SyncLogStatusFailed {
		t.Fatalf("stale row status = %q, want failed", got)
	}
	if got := repo.status("log-inside"); got != types.SyncLogStatusRunning {
		t.Fatalf("in-window row status = %q, want running", got)
	}
}

func TestStaleSyncSweeperStartStopIsIdempotent(_ *testing.T) {
	repo := newSweeperLogRepo()
	sweeper := NewStaleSyncSweeper(repo, newSweeperProbe(), nil)
	sweeper.Start(context.Background())
	sweeper.Start(context.Background()) // second call is a no-op
	sweeper.Stop()
	sweeper.Stop() // stop after stop must not deadlock
}

// githubRunSweeper stands in for the data source repository: the sweep under
// test only needs its GitHub-plan recovery.
type githubRunSweeper struct {
	interfaces.DataSourceRepository
	calls    int
	before   time.Time
	retire   int
	err      error
	live     func(context.Context, string) (bool, error)
	probeErr error
}

func (g *githubRunSweeper) FailOrphanedGitHubDocumentRuns(
	_ context.Context, before time.Time, live func(context.Context, string) (bool, error),
) (int, error) {
	g.calls++
	g.before = before
	g.live = live
	if live != nil {
		_, g.probeErr = live(context.Background(), "ds-1")
	}
	return g.retire, g.err
}

// The periodic pass must retire orphaned GitHub plans with the same window it
// uses for sync logs, and must not be skipped when that store is wired.
func TestSweepOnceRetiresOrphanedGitHubPlans(t *testing.T) {
	logs := newSweeperLogRepo()
	github := &githubRunSweeper{retire: 2}
	sweeper := NewStaleSyncSweeper(logs, newSweeperProbe(), github)

	require.Equal(t, 0, sweeper.SweepOnce(context.Background()))
	require.Equal(t, 1, github.calls)
	// Plans use their own window: their lease is far shorter than a sync log's,
	// and one plan covers a bounded chunk.
	require.WithinDuration(t,
		time.Now().Add(-types.GitHubDocumentPlanStaleWindow), github.before, 2*time.Minute)
	require.False(t, github.before.After(time.Now().Add(-types.GitHubDocumentPlanStaleWindow)))
	// The short window is safe only because the task backend gates it: the
	// sweeper must hand its probe down, not rely on elapsed time alone.
	require.NotNil(t, github.live, "the plan sweep must consult the task backend")
}

// A failure in the GitHub sweep must not stop the sync-log sweep.
func TestSweepOnceKeepsSyncLogRecoveryWhenGitHubSweepFails(t *testing.T) {
	logs := newSweeperLogRepo()
	logs.add("log-orphan", "ds-1", types.SyncLogStatusRunning, staleActivity())
	github := &githubRunSweeper{err: errors.New("store unavailable")}
	sweeper := NewStaleSyncSweeper(logs, newSweeperProbe(), github)

	require.Equal(t, 1, sweeper.SweepOnce(context.Background()))
	require.Equal(t, types.SyncLogStatusFailed, logs.status("log-orphan"))
}
