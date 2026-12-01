package service

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestNextStaleClaimRecheckTaskIDAlternates(t *testing.T) {
	require.Equal(t, "wiki-ingest-recheck-kb-1", nextStaleClaimRecheckTaskID("kb-1", ""))
	require.Equal(t, "wiki-ingest-recheck-kb-1", nextStaleClaimRecheckTaskID("kb-1", "unrelated-id"))
	require.Equal(t, "wiki-ingest-recheck-b-kb-1", nextStaleClaimRecheckTaskID("kb-1", "wiki-ingest-recheck-kb-1"))
	require.Equal(t, "wiki-ingest-recheck-kb-1", nextStaleClaimRecheckTaskID("kb-1", "wiki-ingest-recheck-b-kb-1"))
}

func TestScheduleStaleClaimRecheckCustomDelay(t *testing.T) {
	svc, inspector := newQueuedFollowUpTestService(t)
	payload := WikiIngestPayload{TenantID: 1, KnowledgeBaseID: "kb-self"}

	require.True(t, svc.scheduleStaleClaimRecheckWithDelay(context.Background(), payload, 2*time.Minute))
	tasks, err := inspector.ListScheduledTasks("wiki")
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	require.Equal(t, "wiki-ingest-recheck-kb-self", tasks[0].ID)
	require.Less(t, time.Until(tasks[0].NextProcessAt), 3*time.Minute)
}

func TestWikiInflightActiveCountIgnoresExpiredSlots(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	ctx := context.Background()
	now := time.Now()
	key := wikiInflightPrefix + "kb-live"
	require.NoError(t, rdb.ZAdd(ctx, key,
		redis.Z{Score: float64(now.Add(-time.Minute).UnixMilli()), Member: "expired"},
		redis.Z{Score: float64(now.Add(time.Minute).UnixMilli()), Member: "live-1"},
		redis.Z{Score: float64(now.Add(2 * time.Minute).UnixMilli()), Member: "live-2"},
	).Err())

	count, ok := WikiInflightActiveCount(ctx, rdb, "kb-live")
	require.True(t, ok)
	require.Equal(t, int64(2), count)

	emptyCount, ok := WikiInflightActiveCount(ctx, rdb, "kb-none")
	require.True(t, ok)
	require.Equal(t, int64(0), emptyCount)
}
