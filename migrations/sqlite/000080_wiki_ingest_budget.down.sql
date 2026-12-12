-- Ported from Tencent/WeKnora 032060bcd (000055_wiki_ingest_budget.down.sql).
DROP TABLE wiki_ingest_results;
ALTER TABLE wiki_ingest_plans DROP COLUMN lock_waits;
ALTER TABLE wiki_ingest_page_progress DROP COLUMN handed_off;
ALTER TABLE wiki_ingest_page_progress DROP COLUMN correction;
ALTER TABLE wiki_ingest_page_progress DROP COLUMN attempts;
