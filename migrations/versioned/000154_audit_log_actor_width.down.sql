-- Octo adaptation of upstream PostgreSQL 000135 (Tencent/WeKnora #4929).
-- Refuse to discard audit identity information when existing IDs are wider.
-- Production rollback requires a consistent pre-upgrade restore point.
ALTER TABLE audit_logs ALTER COLUMN actor_user_id TYPE VARCHAR(36);
