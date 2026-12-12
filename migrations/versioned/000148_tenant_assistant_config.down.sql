-- Ported from upstream versioned migration 000120.
ALTER TABLE tenants DROP COLUMN IF EXISTS assistant_config;
