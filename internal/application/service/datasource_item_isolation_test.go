package service

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"testing"

	"github.com/Tencent/WeKnora/internal/datasource"
	werrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type urlFailingIngestSink struct {
	*ingestAckKnowledgeService
	urlErr error
}

func (s *urlFailingIngestSink) CreateKnowledgeFromURL(
	_ context.Context, _, _, _, _ string, _ *bool, _ string, _ []string, _ string,
	_ *types.KnowledgeProcessOverrides,
) (*types.Knowledge, error) {
	if s.urlErr != nil {
		return nil, s.urlErr
	}
	return &types.Knowledge{ID: "url-created"}, nil
}

// Verifies permanent per-item validation rejections (illegal filename/folder,
// invalid URL, malformed JSON replacement, unsupported file URL) stay visible
// with specific codes and advance the cursor without blocking other items.
func TestProcessSync_PermanentValidationRejectionsAdvanceCursor(t *testing.T) {
	cases := []struct {
		name     string
		item     types.FetchedItem
		failure  error
		wantCode string
	}{
		{
			name: "invalid filename validation",
			item: types.FetchedItem{
				ExternalID: "blocked", Title: "bad<script>.png",
				FileName: "dir/bad<script>.png", Content: []byte("png"),
			},
			failure:  werrors.NewValidationError("文件名包含非法字符"),
			wantCode: "invalid_item_name",
		},
		{
			name:     "invalid URL",
			item:     types.FetchedItem{ExternalID: "blocked", Title: "Bad Link", URL: "https://example.invalid"},
			failure:  ErrInvalidURL,
			wantCode: "invalid_url",
		},
		{
			name: "invalid JSON content on replace",
			item: types.FetchedItem{
				ExternalID: "blocked", Title: "config.json",
				FileName: "dir/config.json", Content: []byte("{bad"),
			},
			failure: fmt.Errorf(
				"%w: %w", errInvalidJSONContent, werrors.NewBadRequestError("JSON 文件内容无效，请检查格式"),
			),
			wantCode: "invalid_json_content",
		},
		{
			name: "unsupported file URL extension",
			item: types.FetchedItem{
				ExternalID: "blocked", Title: "clip.mp4",
				FileName: "clip.mp4", URL: "https://example.com/clip.mp4",
			},
			wantCode: "unsupported_file_type",
		},
	}

	for _, tc := range cases {
		for _, streaming := range []bool{false, true} {
			for _, onlyRejected := range []bool{false, true} {
				name := fmt.Sprintf("%s/stream=%v/only=%v", tc.name, streaming, onlyRejected)
				t.Run(name, func(t *testing.T) {
					h := newIngestAckHarness(t, streaming)
					h.connector.items[1] = tc.item
					if onlyRejected {
						h.connector.items = h.connector.items[1:2]
					}
					h.sink.failure = tc.failure
					h.svc.knowledgeService = &urlFailingIngestSink{
						ingestAckKnowledgeService: h.sink,
						urlErr:                    tc.failure,
					}

					require.NoError(t, h.svc.ProcessSync(context.Background(), h.task))
					log := h.syncLogRepo.logs[h.syncLogID]
					assert.Equal(t, types.SyncLogStatusPartial, log.Status)
					assert.Equal(t, types.DataSourceStatusActive, h.ds.Status)
					assert.Equal(t, 1, log.ItemsFailed)
					assert.Equal(t, len(h.connector.items)-1, log.ItemsCreated)

					res, err := log.ParseResult()
					require.NoError(t, err)
					require.Len(t, res.Errors, 1)
					assert.Equal(t, tc.wantCode, res.Errors[0].Code)

					cursor, err := h.ds.ParseSyncCursor()
					require.NoError(t, err)
					assert.Equal(t, len(h.connector.items), ingestAckOffset(cursor))
				})
			}
		}
	}
}

type failingSeafileKnowledgeService struct {
	*seafileKnowledgeService
	failPath string
	failErr  error
}

func (k *failingSeafileKnowledgeService) CreateKnowledgeFromFile(
	ctx context.Context, kbID string, fh *multipart.FileHeader, metadata map[string]string,
	enableMultimodel *bool, customFileName string, tagIDs []string, channel string,
	processOverrides *types.KnowledgeProcessOverrides,
) (*types.Knowledge, error) {
	if metadata["seafile_path"] == k.failPath && k.failErr != nil {
		return nil, k.failErr
	}
	return k.seafileKnowledgeService.CreateKnowledgeFromFile(
		ctx, kbID, fh, metadata, enableMultimodel, customFileName, tagIDs, channel, processOverrides,
	)
}

// Verifies the sibling Seafile streaming connector also isolates a single
// item's ingest failure without blocking remaining files, and retries only the
// failed file on the next incremental sync.
func TestProcessSync_SeafileIsolatesSingleItemIngestFailure(t *testing.T) {
	h := newSeafileSyncHarness(t, true, nil)
	h.server.files["/docs/a_bad.png"] = []byte("png")
	h.server.files["/docs/b_ok.pdf"] = []byte("ok pdf")

	ks := &failingSeafileKnowledgeService{
		seafileKnowledgeService: h.knowledge,
		failPath:                "/docs/a_bad.png",
		failErr:                 errors.New("storage backend rejected png"),
	}
	h.svc.knowledgeService = ks

	log1, err := h.run(t, false)
	require.NoError(t, err)
	assert.Equal(t, types.SyncLogStatusPartial, log1.Status)
	assert.Equal(t, types.DataSourceStatusActive, h.ds.Status)
	assert.Equal(t, 1, log1.ItemsCreated)
	assert.Equal(t, 1, log1.ItemsFailed)

	files := h.cursorFiles(t)
	assert.NotEmpty(t, files["/docs/b_ok.pdf"])
	_, badTracked := files["/docs/a_bad.png"]
	assert.False(t, badTracked, "failed Seafile item must stay out of cursor for retry")

	// A quiet round still has a healthy file even when the only fetched
	// item failed again. The bad item stays pending and the schedule active.
	h.syncLogRepo.logs[h.syncLog.ID].Status = types.SyncLogStatusRunning
	quiet, err := h.run(t, false)
	require.NoError(t, err)
	require.Equal(t, types.DataSourceStatusActive, h.ds.Status)
	require.Equal(t, types.SyncLogStatusPartial, quiet.Status)
	require.Equal(t, 1, quiet.ItemsFailed)
	require.Equal(t, 1, quiet.ItemsTotal)
	require.NotContains(t, h.cursorFiles(t), "/docs/a_bad.png")

	// Next round after recovery: only /docs/a_bad.png is retried.
	ks.failErr = nil
	h.knowledge.created = nil
	h.syncLogRepo.logs[h.syncLog.ID].Status = types.SyncLogStatusRunning
	log2, err := h.run(t, false)
	require.NoError(t, err)
	assert.Equal(t, types.SyncLogStatusSuccess, log2.Status)
	assert.Equal(t, 1, log2.ItemsTotal)
	assert.Equal(t, 1, log2.ItemsCreated)
	require.Len(t, h.knowledge.created, 1)
	assert.Equal(t, "/docs/a_bad.png", h.knowledge.created[0].metadata["seafile_path"])
}

func TestStreamIsolationHonorsCircuitBreakerAndQuota(t *testing.T) {
	h := newIngestAckHarness(t, true)
	h.sink.failure = errors.New("storage offline")
	handler := newStreamHandler(h.svc, h.ds, &types.SyncResult{}, h.syncLogRepo.logs[h.syncLogID])
	handler.isolateItemFailures = true
	ctx := context.Background()
	for round := 0; round < 2; round++ {
		if round > 0 {
			require.NoError(t, handler.Emit(ctx, h.connector.items[0]))
		}
		for i := 1; i < maxConsecutiveIsolatedIngestFailures; i++ {
			require.ErrorIs(t, handler.Emit(ctx, h.connector.items[1]), datasource.ErrItemIngestFailed)
		}
	}
	err := handler.Emit(ctx, h.connector.items[1])
	require.ErrorIs(t, err, h.sink.failure)
	require.NotErrorIs(t, err, datasource.ErrItemIngestFailed)
	require.ErrorIs(t, handler.Checkpoint(ctx, ingestAckCursor(1)), h.sink.failure)

	h.sink.failure = types.NewStorageQuotaExceededError()
	handler = newStreamHandler(h.svc, h.ds, &types.SyncResult{}, h.syncLogRepo.logs[h.syncLogID])
	handler.isolateItemFailures = true
	err = handler.Emit(ctx, h.connector.items[1])
	require.ErrorIs(t, err, h.sink.failure)
	require.NotErrorIs(t, err, datasource.ErrItemIngestFailed)
	require.Equal(t, "storage_quota_exceeded", handler.result.Errors[0].Code)
}
