CREATE TABLE IF NOT EXISTS im_channel_runtime_events (
  id VARCHAR(64) PRIMARY KEY,
  tenant_id BIGINT NOT NULL,
  channel_id VARCHAR(64) NOT NULL,
  platform VARCHAR(32) NOT NULL DEFAULT '',
  event_type VARCHAR(32) NOT NULL,
  reason_code VARCHAR(64) NOT NULL DEFAULT '',
  message TEXT NOT NULL DEFAULT '',
  downtime_seconds BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_im_channel_runtime_events_lookup
  ON im_channel_runtime_events (tenant_id, channel_id, created_at DESC);
