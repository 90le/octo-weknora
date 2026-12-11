-- Data cleanup is intentionally not reversed: we cannot distinguish rows
-- removed by this migration from rows subsequently deleted by a user.
-- Not a production rollback — see docs/ops/rollback.md.
SELECT 1;
