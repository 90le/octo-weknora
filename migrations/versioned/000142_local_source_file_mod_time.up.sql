-- The local-folder walk skips a file without reading it when its size and
-- modification time still match the last indexed observation. Rows written
-- before this column existed carry the zero time, so they take the slow path
-- once and fill it in.
ALTER TABLE local_source_file_states
  ADD COLUMN IF NOT EXISTS source_mod_time TIMESTAMPTZ NOT NULL DEFAULT '0001-01-01 00:00:00+00';
