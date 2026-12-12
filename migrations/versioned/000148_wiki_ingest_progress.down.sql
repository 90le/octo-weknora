-- Ported from Tencent/WeKnora dc74b04fe (000139_wiki_ingest_progress.down.sql).
DROP TABLE IF EXISTS wiki_ingest_page_progress;
DROP TABLE IF EXISTS wiki_ingest_plans;
ALTER TABLE task_pending_ops DROP COLUMN claim_epoch;
