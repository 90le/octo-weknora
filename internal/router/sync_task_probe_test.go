package router

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

// A pending sync task proves the run is still owned by the queue.
func TestHasLiveSyncTaskSeesPendingSyncTask(t *testing.T) {
	server := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	asynqClient := asynq.NewClientFromRedisClient(redisClient)
	t.Cleanup(func() {
		_ = asynqClient.Close()
		_ = redisClient.Close()
	})
	probe := NewAsynqSyncTaskProbe(asynq.NewInspectorFromRedisClient(redisClient))

	enqueueTask(t, asynqClient, types.TypeDataSourceSync,
		`{"data_source_id":"ds-live","sync_log_id":"log-1"}`, "sync-live")

	if live, err := probe.HasLiveSyncTask(context.Background(), "ds-live"); err != nil {
		t.Fatalf("HasLiveSyncTask: %v", err)
	} else if !live {
		t.Fatal("pending sync task must count as a live attempt")
	}
}

// A scheduled task is a delayed retry or continuation: the run is alive.
func TestHasLiveSyncTaskSeesScheduledSyncTask(t *testing.T) {
	server := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	asynqClient := asynq.NewClientFromRedisClient(redisClient)
	t.Cleanup(func() {
		_ = asynqClient.Close()
		_ = redisClient.Close()
	})
	probe := NewAsynqSyncTaskProbe(asynq.NewInspectorFromRedisClient(redisClient))

	scheduleTask(t, asynqClient, types.TypeDataSourceSync,
		`{"data_source_id":"ds-scheduled"}`, "sync-scheduled")

	if live, err := probe.HasLiveSyncTask(context.Background(), "ds-scheduled"); err != nil {
		t.Fatalf("HasLiveSyncTask: %v", err)
	} else if !live {
		t.Fatal("scheduled sync task must count as a live attempt")
	}
}

// An empty queue is the orphan case: nothing can still advance the row.
func TestHasLiveSyncTaskReportsEmptyQueue(t *testing.T) {
	server := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	probe := NewAsynqSyncTaskProbe(asynq.NewInspectorFromRedisClient(redisClient))

	if live, err := probe.HasLiveSyncTask(context.Background(), "ds-orphan"); err != nil {
		t.Fatalf("HasLiveSyncTask: %v", err)
	} else if live {
		t.Fatal("an empty queue must not report a live task")
	}
}

// A task for a different source, or a different task type carrying the same
// source ID, cannot keep this run alive.
func TestHasLiveSyncTaskIgnoresUnrelatedTasks(t *testing.T) {
	server := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	asynqClient := asynq.NewClientFromRedisClient(redisClient)
	t.Cleanup(func() {
		_ = asynqClient.Close()
		_ = redisClient.Close()
	})
	probe := NewAsynqSyncTaskProbe(asynq.NewInspectorFromRedisClient(redisClient))

	enqueueTask(t, asynqClient, types.TypeDataSourceSync,
		`{"data_source_id":"ds-other"}`, "sync-other")
	enqueueTask(t, asynqClient, types.TypeKBDelete,
		`{"data_source_id":"ds-target"}`, "kb-delete-same-source")

	if live, err := probe.HasLiveSyncTask(context.Background(), "ds-target"); err != nil {
		t.Fatalf("HasLiveSyncTask: %v", err)
	} else if live {
		t.Fatal("only a data-source sync task may keep a sync log running")
	}
}

// A read failure is an error, never "no match": the sweep must defer.
func TestHasLiveSyncTaskReportsBackendErrors(t *testing.T) {
	server := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	probe := NewAsynqSyncTaskProbe(asynq.NewInspectorFromRedisClient(redisClient))
	server.Close()

	if _, err := probe.HasLiveSyncTask(context.Background(), "ds-down"); err == nil {
		t.Fatal("expected an error when Redis is down")
	}
}

// The Lite probe has no queue to consult; it must never claim a live task.
func TestLiteSyncTaskProbeReportsNoLiveTask(t *testing.T) {
	probe := NewLiteSyncTaskProbe()
	if live, err := probe.HasLiveSyncTask(context.Background(), "ds-lite"); err != nil {
		t.Fatalf("HasLiveSyncTask: %v", err)
	} else if live {
		t.Fatal("Lite mode must rely on the activity lease, not a queue probe")
	}
}
