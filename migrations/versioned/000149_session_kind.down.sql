-- Ported from upstream versioned migration 000121.
DROP INDEX IF EXISTS idx_sessions_tenant_kind_user_updated;
ALTER TABLE sessions DROP COLUMN kind;
