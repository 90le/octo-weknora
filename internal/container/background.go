// Package container - background-work wiring.
package container

import (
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
