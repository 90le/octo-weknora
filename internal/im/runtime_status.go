package im

import (
	"context"
	"time"
)

// Configuration being enabled does not prove an authenticated live transport.
// This optional interface leaves other platform runtimes unchanged.
type ChannelRuntimeStatus struct {
	State           string                `json:"state"`
	ErrorCode       string                `json:"error_code,omitempty"`
	Message         string                `json:"message,omitempty"`
	UpdatedAt       time.Time             `json:"updated_at"`
	RecoverCount24h int                   `json:"recover_count_24h,omitempty"`
	RecentKickCount int                   `json:"recent_kick_count,omitempty"`
	RecentEvents    []ChannelRuntimeEvent `json:"recent_events,omitempty"`
}
type RuntimeStatusProvider interface{ RuntimeStatus() ChannelRuntimeStatus }

func (s *Service) channelRuntimeStatus(id string, enabled bool) *ChannelRuntimeStatus {
	if !enabled {
		return &ChannelRuntimeStatus{State: "disabled"}
	}
	a, _, active := s.GetChannelAdapter(id)
	if !active {
		return &ChannelRuntimeStatus{State: "unavailable", Message: "此实例未运行该渠道；请检查启动日志或其他实例"}
	}
	if provider, ok := a.(RuntimeStatusProvider); ok {
		status := provider.RuntimeStatus()
		return &status
	}
	return &ChannelRuntimeStatus{State: "initialized", Message: "渠道已初始化，尚无实时连接状态"}
}

func (s *Service) attachRuntimeEventCounts(
	ctx context.Context,
	tenantID uint64,
	statuses map[string]*ChannelRuntimeStatus,
) {
	if s.db == nil || tenantID == 0 || len(statuses) == 0 {
		return
	}
	ids := make([]string, 0, len(statuses))
	for id := range statuses {
		if id != "" {
			ids = append(ids, id)
		}
	}
	countsByChannel := summarizeChannelRuntimeEventCounts(ctx, s.db, tenantID, ids)
	for id, status := range statuses {
		if status == nil {
			continue
		}
		if counts, ok := countsByChannel[id]; ok {
			status.RecoverCount24h = counts.RecoverCount24h
			status.RecentKickCount = counts.RecentKickCount
		}
	}
}

// ListChannelRuntimeEvents returns persisted connection anomaly and recovery
// events for a channel owned by the given tenant.
func (s *Service) ListChannelRuntimeEvents(
	ctx context.Context,
	tenantID uint64,
	channelID string,
	limit int,
) ([]ChannelRuntimeEvent, error) {
	if _, err := s.GetChannelByIDAndTenant(channelID, tenantID); err != nil {
		return nil, err
	}
	return ListChannelRuntimeEvents(ctx, s.db, tenantID, channelID, limit)
}
