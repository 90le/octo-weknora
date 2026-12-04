package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Tencent/WeKnora/internal/datasource/connector/localfolder"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestLocalFolderRetryableFailureKeepsSourceActiveForScheduledRecovery(t *testing.T) {
	f := newMigrationFixture(t)
	ds := &types.DataSource{
		ID:              "local-transient",
		TenantID:        1,
		KnowledgeBaseID: "kb-one",
		Name:            "Knowledge Sync/social studio",
		Type:            localfolder.Type,
		Status:          types.DataSourceStatusActive,
		SyncSchedule:    "0 0 */6 * * *",
	}
	require.NoError(t, f.repo.Create(context.Background(), ds))
	log := &types.SyncLog{
		ID:           "local-timeout-log",
		DataSourceID: ds.ID,
		TenantID:     1,
		Status:       types.SyncLogStatusRunning,
	}
	require.NoError(t, f.logs.Create(context.Background(), log))

	exhaustedCtx := types.WithTaskRetryMetadata(context.Background(), 5, 5)
	result := &types.SyncResult{Total: 19, Skipped: 7, Failed: 12}
	err := f.service.failSyncRun(
		exhaustedCtx,
		ds,
		log,
		result,
		"Sync execution interrupted: context deadline exceeded",
		false,
		context.DeadlineExceeded,
		true,
	)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	storedLog, err := f.logs.FindByID(context.Background(), log.ID)
	require.NoError(t, err)
	require.Equal(t, types.SyncLogStatusFailed, storedLog.Status)
	require.NotNil(t, storedLog.FinishedAt)
	require.Contains(t, storedLog.ErrorMessage, "context deadline exceeded")

	storedDS, err := f.repo.FindByID(context.Background(), ds.ID)
	require.NoError(t, err)
	require.Equal(t, types.DataSourceStatusActive, storedDS.Status)
	require.Contains(t, storedDS.ErrorMessage, "context deadline exceeded")

	require.NoError(t, f.scheduler.Start(context.Background()))
	defer f.scheduler.Stop()
	require.Equal(t, 1, f.scheduler.EntryCount())
}

func TestLocalFolderPermanentFailureMarksSourceError(t *testing.T) {
	f := newMigrationFixture(t)
	ds := &types.DataSource{
		ID:              "local-permanent",
		TenantID:        1,
		KnowledgeBaseID: "kb-one",
		Name:            "Knowledge Sync/permanent",
		Type:            localfolder.Type,
		Status:          types.DataSourceStatusActive,
		SyncSchedule:    "0 0 */6 * * *",
	}
	require.NoError(t, f.repo.Create(context.Background(), ds))
	log := &types.SyncLog{
		ID:           "local-perm-log",
		DataSourceID: ds.ID,
		TenantID:     1,
		Status:       types.SyncLogStatusRunning,
	}
	require.NoError(t, f.logs.Create(context.Background(), log))

	result := &types.SyncResult{
		Total:  1,
		Failed: 1,
		Errors: []types.SyncItemError{{Code: "local_deletion_guard", Message: "deletion review required"}},
	}
	err := f.service.failSyncRun(
		context.Background(),
		ds,
		log,
		result,
		"deletion review required",
		false,
		fmt.Errorf("deletion review required"),
		false,
	)
	require.Error(t, err)

	storedDS, err := f.repo.FindByID(context.Background(), ds.ID)
	require.NoError(t, err)
	require.Equal(t, types.DataSourceStatusError, storedDS.Status)
}

func TestPreparedFileFailureClassifiesPerFileIndexingTimeout(t *testing.T) {
	s := &DataSourceService{}
	cause := fmt.Errorf("document indexing is not ready; previous version preserved: %w", context.DeadlineExceeded)

	classified := s.preparedFileFailure(context.Background(), "kid-1", cause)
	var stageFailure *sourceIngestFailure
	require.ErrorAs(t, classified, &stageFailure)
	require.Equal(t, "indexing_timeout", stageFailure.code)
	require.Contains(t, stageFailure.message, "Timed out waiting")
	require.ErrorIs(t, classified, context.DeadlineExceeded)

	// When the parent sync context itself is already expired, preserve raw error.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	unclassified := s.preparedFileFailure(canceledCtx, "kid-1", cause)
	var none *sourceIngestFailure
	require.False(t, errors.As(unclassified, &none))
}
