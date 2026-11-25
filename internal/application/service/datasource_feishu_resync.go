package service

import (
	"context"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
)

// feishuSettingResyncRequired is the one-shot upgrade marker key. Legacy
// feishu/lark data sources are stamped by migration 000146 (sqlite 000062).
const feishuSettingResyncRequired = "resync_required"

// resyncRequired reads the one-shot upgrade marker out of parsed config
// Settings. Tolerates both bool and string encodings. The marker is stamped
// onto legacy feishu/lark data sources by migration 000146 (sqlite 000062)
// when the per-source parse_mode shipped; it upgrades their next sync — even
// a scheduled incremental one — to a full pass so existing documents re-ingest
// with folder paths and block-level parsing.
func resyncRequired(cfg *types.DataSourceConfig) bool {
	if cfg == nil {
		return false
	}
	switch v := cfg.Settings[feishuSettingResyncRequired].(type) {
	case bool:
		return v
	case string:
		return v == "true"
	default:
		return false
	}
}

func requiresFeishuResync(ds *types.DataSource, cfg *types.DataSourceConfig) bool {
	switch ds.Type {
	case "feishu", "lark", "feishu_drive", "lark_drive":
		return resyncRequired(cfg)
	default:
		return false
	}
}

// Only a repository that can compare the old configuration and update the
// marker atomically may acknowledge a completed upgrade. A full-row write
// could silently restore stale credentials, schedules or pause state.
type feishuMarkerStore interface {
	ClearFeishuResyncMarker(context.Context, *types.DataSource, types.JSON) error
}

func (s *DataSourceService) clearResyncMarker(ctx context.Context, ds *types.DataSource) {
	store, ok := s.dsRepo.(feishuMarkerStore)
	if !ok {
		logger.Warnf(ctx, "resync marker store unavailable: ds=%s", ds.ID)
		return
	}
	fresh, err := s.dsRepo.FindByID(ctx, ds.ID)
	if err != nil || fresh == nil {
		logger.Warnf(ctx, "resync marker re-read failed: ds=%s err=%v", ds.ID, err)
		return
	}
	if fresh.TenantID != ds.TenantID || fresh.KnowledgeBaseID != ds.KnowledgeBaseID || fresh.Type != ds.Type {
		return
	}
	cfg, err := fresh.ParseConfig()
	if err != nil || !requiresFeishuResync(fresh, cfg) {
		return
	}
	delete(cfg.Settings, feishuSettingResyncRequired)
	blob, err := cfg.ToJSON()
	if err != nil {
		logger.Warnf(ctx, "resync marker configuration encode failed: ds=%s err=%v", ds.ID, err)
		return
	}
	if err := store.ClearFeishuResyncMarker(ctx, fresh, blob); err != nil {
		logger.Warnf(ctx, "failed to clear resync marker: ds=%s err=%v", ds.ID, err)
	}
}
