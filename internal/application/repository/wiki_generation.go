package repository

import (
	"encoding/json"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// WikiGenerationRow combines the latest archived ingest failure with the
// current document, queue, and Wiki publication state.
type WikiGenerationRow struct {
	KnowledgeID  string
	Title        string
	ParseStatus  string
	EnableStatus string
	FailedAt     time.Time
	FailCount    int
	Failure      json.RawMessage
	Published    bool
	PendingID    int64
	EnqueuedAt   *time.Time
	ClaimedAt    *time.Time
	RetryCount   int
	SpanStatus   string
	SpanStarted  *time.Time
	SpanCode     string
	SpanError    string
}

// ListWikiGenerationRows joins active/queued pending ops and archived ingest
// failures within one knowledge base so operators see both in-flight/waiting
// documents and retryable failures in one view.
func ListWikiGenerationRows(
	db *gorm.DB, tenantID uint64, kbID, taskType, after string, ids []string, limit int,
) ([]WikiGenerationRow, error) {
	scope := db.Session(&gorm.Session{NewDB: true})
	// Both supported databases return a scalar from ->>. Scope filtering
	// excludes queue-level snapshots and retract failures.
	failureIDs := scope.Model(&types.TaskDeadLetter{}).
		Select("related_id AS knowledge_id").
		Where("tenant_id = ? AND scope = ? AND scope_id = ? AND task_type = ?",
			tenantID, types.TaskScopeKnowledgeBase, kbID, taskType).
		Where("related_id > ? AND payload ->> 'op' = 'ingest'", after)
	pendingIDs := scope.Model(&types.TaskPendingOp{}).
		Select("dedup_key AS knowledge_id").
		Where("tenant_id = ? AND scope = ? AND scope_id = ? AND task_type = ?",
			tenantID, types.TaskScopeKnowledgeBase, kbID, taskType).
		Where("dedup_key > ? AND op = 'ingest'", after)
	if len(ids) > 0 {
		failureIDs = failureIDs.Where("related_id IN ?", ids)
		pendingIDs = pendingIDs.Where("dedup_key IN ?", ids)
	}
	candidates := scope.Raw("? UNION ?", pendingIDs, failureIDs)

	refs := "json_each(page.source_refs) ref"
	refValue := "ref.value"
	if db.Name() == "postgres" {
		refs = "jsonb_array_elements_text(page.source_refs) AS ref(value)"
	}
	published := `EXISTS (
		SELECT 1 FROM wiki_pages page, ` + refs + `
		WHERE page.tenant_id = k.tenant_id AND page.knowledge_base_id = k.knowledge_base_id
			AND page.status = 'published' AND page.page_type <> 'index'
			AND (` + refValue + ` = k.id OR SUBSTR(` + refValue + `, 1, LENGTH(k.id) + 1) = k.id || '|')
	)`
	var rows []WikiGenerationRow
	err := scope.Table("(?) AS candidate", candidates).
		Select(`k.id AS knowledge_id, k.title, k.parse_status, k.enable_status,
			failure.failed_at, COALESCE(failure.fail_count, 0) AS fail_count,
			failure.payload AS failure, `+published+` AS published,
			COALESCE(pending.id, 0) AS pending_id, pending.enqueued_at, pending.claimed_at,
			COALESCE(pending.fail_count, 0) AS retry_count,
			COALESCE(span.status, '') AS span_status, span.started_at AS span_started,
			COALESCE(span.error_code, '') AS span_code, COALESCE(span.error_message, '') AS span_error`).
		Joins(`JOIN knowledges k ON k.id = candidate.knowledge_id AND k.tenant_id = ?
			AND k.knowledge_base_id = ? AND k.deleted_at IS NULL`, tenantID, kbID).
		Joins(`LEFT JOIN task_dead_letters failure ON failure.id = (
			SELECT MAX(f.id) FROM task_dead_letters f WHERE f.tenant_id = ?
				AND f.scope = ? AND f.scope_id = ? AND f.task_type = ?
				AND f.related_id = k.id AND f.payload ->> 'op' = 'ingest'
		)`, tenantID, types.TaskScopeKnowledgeBase, kbID, taskType).
		Joins(`LEFT JOIN task_pending_ops pending ON pending.id = (
			SELECT MAX(p.id) FROM task_pending_ops p WHERE p.tenant_id = ?
				AND p.scope = ? AND p.scope_id = ? AND p.task_type = ?
				AND p.dedup_key = k.id
		)`, tenantID, types.TaskScopeKnowledgeBase, kbID, taskType).
		Joins(`LEFT JOIN knowledge_processing_spans span ON span.id = (
			SELECT MAX(s.id) FROM knowledge_processing_spans s
			WHERE s.knowledge_id = k.id AND s.name = 'postprocess.wiki'
		)`).
		Order("k.id").Limit(limit).Scan(&rows).Error
	return rows, err
}
