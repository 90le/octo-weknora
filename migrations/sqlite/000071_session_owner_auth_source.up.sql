-- Ported from Tencent/WeKnora #4507, upstream sqlite 000046.
ALTER TABLE sessions ADD COLUMN owner_auth_source VARCHAR(32) NOT NULL DEFAULT '';
