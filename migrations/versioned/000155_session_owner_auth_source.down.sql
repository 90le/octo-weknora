-- Ported from Tencent/WeKnora #4507, upstream versioned 000129.
ALTER TABLE sessions DROP COLUMN IF EXISTS owner_auth_source;
