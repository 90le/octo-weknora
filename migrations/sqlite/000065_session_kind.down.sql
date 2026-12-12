-- Ported from upstream sqlite migration 000039.
DROP INDEX IF EXISTS idx_sessions_tenant_kind_user_updated;
ALTER TABLE sessions DROP COLUMN kind;
