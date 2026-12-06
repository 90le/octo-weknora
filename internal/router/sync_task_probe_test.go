package router

import (
	"context"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

// newSyncProbeFixture starts an in-memory Redis, an asynq client, and the probe
// under test. miniredis backs the real asynq inspector, so pending / scheduled /
// retry / active state is read the same way production reads Redis.
func newSyncProbeFixture(t *testing.T) (*asynq.Client, interfaces.SyncTaskProbe) {
	t.Helper()
	server := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	asynqClient := asynq.NewClientFromRedisClient(redisClient)
	t.Cleanup(func() {
		_ = asynqClient.Close()
		_ = redisClient.Close()
	})
	return asynqClient, NewAsynqSyncTaskProbe(asynq.NewInspectorFromRedisClient(redisClient))
}

// enqueueIn places a task in a specific queue, as the production producers do.
func enqueueIn(t *testing.T, client *asynq.Client, queue, taskType, payload, taskID string) {
	t.Helper()
	if _, err := client.Enqueue(
		asynq.NewTask(taskType, []byte(payload)),
		asynq.Queue(queue),
		asynq.TaskID(taskID),
	); err != nil {
		t.Fatalf("enqueue %s in %s: %v", taskID, queue, err)
	}
}

// A pending sync task proves the run is still owned by the queue. The task is
// placed on the sync queue, which is where the scheduler and the manual path
// both send it (internal/datasource/scheduler.go and datasource_service.go).
func TestHasLiveSyncTaskSeesPendingSyncTask(t *testing.T) {
	client, probe := newSyncProbeFixture(t)
	enqueueIn(t, client, types.QueueSync, types.TypeDataSourceSync,
		`{"data_source_id":"ds-live","sync_log_id":"log-1"}`, "sync-live")

	if live, err := probe.HasLiveSyncTask(context.Background(), "ds-live"); err != nil {
		t.Fatalf("HasLiveSyncTask: %v", err)
	} else if !live {
		t.Fatal("pending sync task must count as a live attempt")
	}
}

// A sync task on any other configured queue must also count: the probe scans
// every queue so a future producer cannot look like an orphan.
func TestHasLiveSyncTaskSeesSyncTaskOnAnotherQueue(t *testing.T) {
	client, probe := newSyncProbeFixture(t)
	enqueueIn(t, client, types.QueueDefault, types.TypeDataSourceSync,
		`{"data_source_id":"ds-elsewhere"}`, "sync-elsewhere")

	if live, err := probe.HasLiveSyncTask(context.Background(), "ds-elsewhere"); err != nil {
		t.Fatalf("HasLiveSyncTask: %v", err)
	} else if !live {
		t.Fatal("a sync task on another queue must still count as a live attempt")
	}
}

// A scheduled task is a delayed retry or continuation: the run is alive.
func TestHasLiveSyncTaskSeesScheduledSyncTask(t *testing.T) {
	client, probe := newSyncProbeFixture(t)
	if _, err := client.Enqueue(
		asynq.NewTask(types.TypeDataSourceSync, []byte(`{"data_source_id":"ds-scheduled"}`)),
		asynq.Queue(types.QueueSync),
		asynq.TaskID("sync-scheduled"),
		asynq.ProcessAt(time.Now().Add(time.Hour)),
	); err != nil {
		t.Fatalf("schedule sync task: %v", err)
	}

	if live, err := probe.HasLiveSyncTask(context.Background(), "ds-scheduled"); err != nil {
		t.Fatalf("HasLiveSyncTask: %v", err)
	} else if !live {
		t.Fatal("scheduled sync task must count as a live attempt")
	}
}

// An empty queue is the orphan case: nothing can still advance the row.
func TestHasLiveSyncTaskReportsEmptyQueue(t *testing.T) {
	_, probe := newSyncProbeFixture(t)
	if live, err := probe.HasLiveSyncTask(context.Background(), "ds-orphan"); err != nil {
		t.Fatalf("HasLiveSyncTask: %v", err)
	} else if live {
		t.Fatal("an empty queue must not report a live task")
	}
}

// A task for a different source, or a different task type carrying the same
// source ID, cannot keep this run alive.
func TestHasLiveSyncTaskIgnoresUnrelatedTasks(t *testing.T) {
	client, probe := newSyncProbeFixture(t)
	enqueueIn(t, client, types.QueueSync, types.TypeDataSourceSync,
		`{"data_source_id":"ds-other"}`, "sync-other")
	enqueueIn(t, client, types.QueueSync, types.TypeKBDelete,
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
