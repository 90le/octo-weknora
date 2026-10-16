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

// clearResyncMarker removes the one-shot upgrade marker after the upgraded sync
// succeeded so it never fires again. Streaming path only: the feishu/lark
// connectors the migration tags all implement StreamingConnector.
func (s *DataSourceService) clearResyncMarker(ctx context.Context, ds *types.DataSource) {
	cfg, err := ds.ParseConfig()
	if err == nil && cfg.Settings[feishuSettingResyncRequired] == nil {
		return
	}
	// Re-read the row before writing: the upgraded sync may have run long, and
	// a full-row Update from the sync-start snapshot would silently revert
	// concurrent user edits (settings, resource_ids, schedule…). Only the
	// marker removal is ours to persist.
	fresh, err := s.dsRepo.FindByID(ctx, ds.ID)
	if err != nil {
		logger.Warnf(ctx, "failed to clear resync_required marker, re-read failed: ds=%s err=%v", ds.ID, err)
		return
	}
	cfg, err = fresh.ParseConfig()
	if err != nil {
		logger.Warnf(ctx, "failed to clear resync_required marker, config unreadable: ds=%s err=%v", ds.ID, err)
		return
	}
	if cfg.Settings[feishuSettingResyncRequired] == nil {
		return
	}
	delete(cfg.Settings, feishuSettingResyncRequired)
	blob, err := cfg.ToJSON()
	if err != nil {
		logger.Warnf(ctx, "failed to clear resync_required marker, config re-encode failed: ds=%s err=%v", ds.ID, err)
		return
	}
	fresh.Config = blob
	if err := s.dsRepo.Update(ctx, fresh); err != nil {
		logger.Warnf(ctx, "failed to clear resync_required marker: ds=%s err=%v", ds.ID, err)
	}
}
