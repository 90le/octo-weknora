package interfaces

import (
	"context"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/hibiken/asynq"
)

// SourceSnapshotReader is the read-only directory contract for native UI and
// Agent adapters. Callers must carry a resolved native KB read grant.
type SourceSnapshotReader interface {
	ListSourceSnapshots(context.Context, string) ([]types.SourceSummary, error)
	SourceTree(context.Context, string, string, string, string, int) (*types.SourceTree, error)
	ReadSourceFile(context.Context, string, string, string, string, int, int) (*types.SourceRead, error)
	SearchSourceFiles(context.Context, string, string, string, string, string) (*types.SourceSearch, error)
}

// DataSourceService defines the interface for data source management operations
type DataSourceService interface {
	// PreviewGitHubDocumentScope inspects only GitHub tree metadata for one
	// authorized KB/source. It never persists selection, fetches blobs or syncs.
	PreviewGitHubDocumentScope(context.Context, uint64, string, *types.GitHubDocumentScopePreviewRequest) (*types.GitHubDocumentScopePreview, error)

	// DiscoverGitHubRepositories returns one safe, paginated page of candidate
	// repositories. It does not persist credentials, sources, or sync tasks.
	DiscoverGitHubRepositories(ctx context.Context, req *types.GitHubDiscoveryRequest) (*types.GitHubDiscoveryResponse, error)

	// CreateGitHubBatch creates a bounded set of ordinary GitHub data sources.
	// Each repository keeps its own authorization, status, log and snapshot.
	CreateGitHubBatch(ctx context.Context, req *types.GitHubBatchRequest) (*types.GitHubBatchResponse, error)

	// CreateDataSource creates a new data source configuration
	CreateDataSource(ctx context.Context, ds *types.DataSource) (*types.DataSource, error)

	// GetDataSource retrieves a data source by ID
	GetDataSource(ctx context.Context, id string) (*types.DataSource, error)

	// ListDataSources lists all data sources for a knowledge base
	ListDataSources(ctx context.Context, kbID string) ([]*types.DataSource, error)

	// UpdateDataSource updates an existing data source
	UpdateDataSource(ctx context.Context, ds *types.DataSource) (*types.DataSource, error)

	// PatchDataSourceSyncSettings writes only the selected sync settings.
	PatchDataSourceSyncSettings(
		ctx context.Context,
		before, after *types.DataSource,
		fields []string,
	) (
		*types.DataSource,
		error,
	)
	// DeleteDataSource deletes a data source (soft delete)
	DeleteDataSource(ctx context.Context, id string) error

	// PreviewDataSourceDelete reports generated knowledge and issues the
	// short-lived confirmation token needed by a purge request. It does not
	// change the source or knowledge base.
	PreviewDataSourceDelete(ctx context.Context, id string) (*types.DataSourceDeletePreview, error)

	// DeleteDataSourceWithMode explicitly selects detach (the legacy behavior)
	// or purge_generated. The latter is allowed only with a valid preview token
	// bound to the exact current source contents.
	DeleteDataSourceWithMode(
		ctx context.Context,
		id string,
		req *types.DataSourceDeleteRequest,
	) (*types.DataSourceDeleteResult, error)

	// UpdateDataSourceCredentials replaces the connector credential map.
	// DataSource credentials are per-connector atomic — there is no
	// individual-field PUT, the whole map gets replaced. Returns the updated
	// data source so the caller can re-fetch the redacted shape.
	UpdateDataSourceCredentials(
		ctx context.Context, id string, credentials map[string]interface{},
	) (*types.DataSource, error)

	// ClearDataSourceCredentials wipes the connector credential map.
	// Idempotent on already-empty credentials.
	ClearDataSourceCredentials(ctx context.Context, id string) error

	// ValidateConnection tests the connection to an external data source
	ValidateConnection(ctx context.Context, dsID string) error

	// ValidateCredentials tests connectivity using raw credentials without persisting anything.
	// This is used by the frontend "Test Connection" button before creating a data source.
	ValidateCredentials(ctx context.Context, connectorType string, credentials map[string]interface{}) error

	// ListAvailableResources lists resources available for sync in the external system.
	// parentID enables lazy loading: "" lists the top level, a resource ExternalID lists its children.
	ListAvailableResources(ctx context.Context, dsID string, parentID string) ([]types.Resource, error)

	// ResolveResourceAncestors returns the deduplicated ExternalIDs of every
	// ancestor that must be expanded to reveal the given (possibly deeply nested)
	// resources in a lazily-loaded picker. Used to restore an existing selection
	// when editing a data source.
	ResolveResourceAncestors(ctx context.Context, dsID string, resourceIDs []string) ([]string, error)

	// ManualSync triggers an immediate sync for a data source
	ManualSync(ctx context.Context, dsID string) (*types.SyncLog, error)

	// PreviewRestartInterruptedRecovery builds a read-only, signed recovery
	// plan for local file-backed GitHub candidates that were marked failed by
	// the restart cleanup path.
	PreviewRestartInterruptedRecovery(ctx context.Context, dsID string) (*types.DataSourceRestartRecoveryPreview, error)

	// StartRestartInterruptedRecovery accepts only a fresh preview token. It
	// persists an approved plan and queues its worker; it never accepts caller
	// supplied file paths, candidate IDs, URLs, or provider credentials.
	StartRestartInterruptedRecovery(ctx context.Context, dsID string, req *types.DataSourceRestartRecoveryRequest) (*types.DataSourceRestartRecoveryRun, error)

	// GetRestartInterruptedRecoveryRun reads one tenant-scoped durable run.
	GetRestartInterruptedRecoveryRun(ctx context.Context, runID string) (*types.DataSourceRestartRecoveryRun, error)

	// PauseDataSource pauses a data source's scheduled syncs
	PauseDataSource(ctx context.Context, id string) error

	// ResumeDataSource resumes a paused data source
	ResumeDataSource(ctx context.Context, id string) error

	// GetSyncLogs retrieves sync history for a data source
	GetSyncLogs(ctx context.Context, dsID string, limit int, offset int) ([]*types.SyncLog, error)

	// GetSyncLog retrieves a specific sync log entry
	GetSyncLog(ctx context.Context, syncLogID string) (*types.SyncLog, error)

	// ProcessSync handles the actual sync operation (called by asynq task)
	ProcessSync(ctx context.Context, task *asynq.Task) error

	// ProcessRestartInterruptedRecovery advances an approved local-file replay
	// plan. It is a task handler, never an HTTP request path.
	ProcessRestartInterruptedRecovery(ctx context.Context, task *asynq.Task) error
}

// DataSourceRepository defines database access patterns for data sources
type DataSourceRepository interface {
	// Create inserts a new data source record
	Create(ctx context.Context, ds *types.DataSource) error

	// FindByID retrieves a data source by ID
	FindByID(ctx context.Context, id string) (*types.DataSource, error)

	// FindByKnowledgeBase lists all data sources for a knowledge base
	FindByKnowledgeBase(ctx context.Context, kbID string) ([]*types.DataSource, error)

	// Update updates an existing data source
	Update(ctx context.Context, ds *types.DataSource) error

	// UpdateStatus changes only the lifecycle status, leaving sync progress
	// written by an in-flight worker intact.
	UpdateStatus(ctx context.Context, id, status string) error
	// PatchSyncSettings updates named settings, checking the original config when replacing resource selection.
	PatchSyncSettings(ctx context.Context, ds *types.DataSource, expectedConfig types.JSON, fields []string) error

	// UpdateSyncState updates only fields produced by a sync run.
	UpdateSyncState(ctx context.Context, ds *types.DataSource) error

	// Delete performs a soft delete
	Delete(ctx context.Context, id string) error

	// FindActive retrieves all active data sources (used for scheduling)
	FindActive(ctx context.Context) ([]*types.DataSource, error)
}

// SyncTaskProbe reports whether the task backend still holds a live task for a
// data source's sync run. One sync_logs row spans every queue retry attempt, so
// a running row is only safe to fail when its activity lease has expired AND
// no task remains pending, scheduled, waiting to retry, or executing.
//
// Implementations differ by deployment: the Redis/Asynq backend inspects the
// queues, while Lite mode (in-process goroutines) has no durable queue and
// reports false because its retry backoff and attempt timeout are both shorter
// than the stale activity window.
type SyncTaskProbe interface {
	// HasLiveSyncTask reports whether a pending / scheduled / retry / active
	// task (of any type that carries a data_source_id) still references the
	// given data source. It returns an error when the backend cannot be read
	// authoritatively; callers must treat that as "cannot prove orphaned" and
	// defer recovery.
	HasLiveSyncTask(ctx context.Context, dataSourceID string) (bool, error)
}

// SyncLogRepository defines database access patterns for sync logs
type SyncLogRepository interface {
	// Create inserts a new sync log entry
	Create(ctx context.Context, log *types.SyncLog) error

	// FindByID retrieves a sync log by ID
	FindByID(ctx context.Context, id string) (*types.SyncLog, error)

	// FindByDataSource lists sync logs for a data source with pagination
	FindByDataSource(ctx context.Context, dsID string, limit int, offset int) ([]*types.SyncLog, error)

	// FindLatest retrieves the most recent sync log for a data source
	FindLatest(ctx context.Context, dsID string) (*types.SyncLog, error)

	// HasRunningSync checks if a data source has any sync currently in "running" status.
	// Used to prevent overlapping sync executions.
	HasRunningSync(ctx context.Context, dsID string) (bool, error)

	// FindRunningSyncLogs lists running sync logs whose activity lease expired
	// before the given time (nil lists every running row). updated_at is the
	// lease because one row spans every Asynq retry attempt; started_at is only
	// its fallback. A row inside its lease must not be failed.
	FindRunningSyncLogs(ctx context.Context, before *time.Time) ([]*types.SyncLog, error)

	// FailRunningSyncLogIfStale is the compare-and-set recovery write for one
	// row. It re-checks the same lease condition in the UPDATE, so a worker
	// that recorded progress after the scan keeps its run. It returns false
	// when the row is already terminal or active again.
	FailRunningSyncLogIfStale(
		ctx context.Context, id string, before *time.Time, message string, finishedAt time.Time,
	) (bool, error)

	// Update updates an existing sync log entry
	Update(ctx context.Context, log *types.SyncLog) error

	// UpdateResult updates only fields produced by a sync run.
	UpdateResult(ctx context.Context, log *types.SyncLog) error

	// UpdateResultIfRunning is the worker-safe counterpart to UpdateResult.
	// It applies a progress or terminal result only while the durable run is
	// still running, so an old worker cannot overwrite a cancellation, startup
	// recovery failure, or another terminal outcome.
	// It returns false, nil when the row was already terminal.
	UpdateResultIfRunning(ctx context.Context, log *types.SyncLog) (bool, error)

	// CancelPendingByDataSource marks all non-terminal sync logs for a data source as canceled.
	CancelPendingByDataSource(ctx context.Context, dsID string) error

	// CleanupOldLogs deletes expired terminal logs using each source's policy.
	// Failed logs of live sources are retained because they may be awaiting retry.
	// defaultRetentionDays applies to missing sources and unset policies.
	CleanupOldLogs(ctx context.Context, defaultRetentionDays int) error
}
