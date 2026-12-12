-- Ported from upstream sqlite migration 000038.
ALTER TABLE tenants ADD COLUMN assistant_config TEXT;
