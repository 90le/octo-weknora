// Package container - background-work wiring.
package container

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/dig"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/background"
	"github.com/Tencent/WeKnora/internal/stream"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// Activity and handler providers are optional and must both be present
// before a run can use background work.
type backgroundInputs struct {
	dig.In
	Streams  interfaces.StreamManager
	Registry interfaces.ActivityRegistry `optional:"true"`
	Handler  interfaces.WorkHandler      `optional:"true"`
}

func newBackgroundWork(in backgroundInputs) *service.BackgroundWork {
	work := service.NewBackgroundWork(in.Registry, newBackgroundNoticeInbox(in.Streams))
	work.Handler = in.Handler
	return work
}

// newBackgroundNoticeInbox returns the completion-notice inbox. With Redis it
// lives next to the steer lists; otherwise it is process-local, like the
// in-memory stream manager it follows.
func newBackgroundNoticeInbox(streams interfaces.StreamManager) interfaces.NoticeInbox {
	if redisStreams, ok := streams.(*stream.RedisStreamManager); ok {
		return stream.NewRedisNoticeInbox(redisStreams, nil)
	}
	return background.NewMemoryNoticeInbox(nil)
}

// newRemoteShellJobService wires the shell feature into BackgroundWork:
// Handler, the throttled keep-aliver, and (when Redis is configured) the job
// index. Dig provides the build-tagged newShellJobService; the web stub
// forwards here. The agent service depends on that constructor, so dig builds
// it first.
func newRemoteShellJobService(
	rdb *redis.Client,
	pinned *service.PinnedSessionSandbox,
	bg *service.BackgroundWork,
	streams interfaces.StreamManager,
) *service.ShellJobService {
	var index *service.ShellJobIndex
	if rdb != nil {
		index = service.NewShellJobIndex(rdb, sandboxRedisNamespace())
	}
	// A nil stream manager must stay a nil pointer. Storing (*Emitter)(nil)
	// in the lifecycle's event interface panics on the first call.
	var events *service.BackgroundEventEmitter
	if streams != nil {
		events = service.NewBackgroundEventEmitter(streams)
	}
	svc := service.NewShellJobService(pinned, bg, index, events, service.NewBackgroundKeepAliver(pinned))
	if bg != nil {
		bg.Handler = svc
	}
	return svc
}

// startShellJobSweeper runs the remote handoff loop. Lite has no Redis index,
// so RemoteAvailable is false and nothing is started.
func startShellJobSweeper(svc *service.ShellJobService, cleaner interfaces.ResourceCleaner) {
	if svc == nil || !svc.RemoteAvailable() || cleaner == nil {
		return
	}
	sweeperCtx, stop := context.WithCancel(context.Background())
	svc.StartSweeper(sweeperCtx, 5*time.Second)
	cleaner.RegisterWithName("ShellJobSweeper", func() error {
		stop()
		return nil
	})
}
