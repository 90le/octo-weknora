package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// RuntimeWikiKBBacklog summarizes durable Wiki pending ops for one KB.
type RuntimeWikiKBBacklog struct {
	KBID          string `json:"kb_id"`
	KBName        string `json:"kb_name"`
	TenantID      uint64 `json:"tenant_id"`
	Total         int64  `json:"total"`
	Running       int64  `json:"running"`
	Queued        int64  `json:"queued"`
	Stalled       int64  `json:"stalled"`
	ActiveBatches int64  `json:"active_batches"`
}

// RuntimeWikiBacklog surfaces the durable PostgreSQL/SQLite task_pending_ops
// backlog for Wiki alongside the ephemeral Redis asynq trigger queue so
// operators never see "0" in System Runtime Queues while a KB still has
// queued or orphaned-claim Wiki documents.
type RuntimeWikiBacklog struct {
	Total          int64                  `json:"total"`
	Running        int64                  `json:"running"`
	Queued         int64                  `json:"queued"`
	Stalled        int64                  `json:"stalled"`
	KnowledgeBases []RuntimeWikiKBBacklog `json:"knowledge_bases"`
}

// SetRuntimeWikiDeps attaches optional durable-queue dependencies used by
// GetRuntimeQueues and RecoverRuntimeWikiStalled without changing
// NewSystemHandler's constructor signature.
func (h *SystemHandler) SetRuntimeWikiDeps(
	db *gorm.DB, redisClient *redis.Client, taskEnqueuer interfaces.TaskEnqueuer,
) {
	h.runtimeDB = db
	h.runtimeRedis = redisClient
	h.runtimeTaskEnqueuer = taskEnqueuer
	if db != nil {
		h.documentProgress = service.NewDocumentProgressService(db, taskEnqueuer)
	} else {
		h.documentProgress = nil
	}
}

func (h *SystemHandler) runtimeWikiBacklog(ctx context.Context) *RuntimeWikiBacklog {
	if h.runtimeDB == nil {
		return nil
	}
	type aggRow struct {
		TenantID uint64 `gorm:"column:tenant_id"`
		KBID     string `gorm:"column:scope_id"`
		KBName   string `gorm:"column:kb_name"`
		Total    int64  `gorm:"column:total"`
		Claimed  int64  `gorm:"column:claimed"`
	}
	var rows []aggRow
	err := h.runtimeDB.WithContext(ctx).
		Table("task_pending_ops p").
		Select(`p.tenant_id, p.scope_id, COALESCE(kb.name, '') AS kb_name,
			COUNT(*) AS total,
			SUM(CASE WHEN p.claimed_at IS NOT NULL THEN 1 ELSE 0 END) AS claimed`).
		Joins("LEFT JOIN knowledge_bases kb ON kb.id = p.scope_id AND kb.tenant_id = p.tenant_id "+
			"AND kb.deleted_at IS NULL").
		Where("p.scope = ? AND p.task_type IN ?", types.TaskScopeKnowledgeBase,
			[]string{types.TypeWikiIngest, types.TypeWikiFinalize}).
		Group("p.tenant_id, p.scope_id, kb.name").
		Order("total DESC, p.scope_id ASC").
		Limit(50).
		Scan(&rows).Error
	if err != nil {
		logger.Warnf(ctx, "get runtime wiki backlog failed: %v", err)
		return nil
	}

	backlog := &RuntimeWikiBacklog{
		KnowledgeBases: make([]RuntimeWikiKBBacklog, 0, len(rows)),
	}
	for _, row := range rows {
		activeBatches, redisChecked := service.WikiInflightActiveCount(ctx, h.runtimeRedis, row.KBID)
		queued := row.Total - row.Claimed
		if queued < 0 {
			queued = 0
		}
		var running, stalled int64
		if redisChecked && activeBatches == 0 {
			stalled = row.Claimed
		} else {
			running = row.Claimed
		}
		backlog.Total += row.Total
		backlog.Running += running
		backlog.Queued += queued
		backlog.Stalled += stalled
		backlog.KnowledgeBases = append(backlog.KnowledgeBases, RuntimeWikiKBBacklog{
			KBID:          row.KBID,
			KBName:        row.KBName,
			TenantID:      row.TenantID,
			Total:         row.Total,
			Running:       running,
			Queued:        queued,
			Stalled:       stalled,
			ActiveBatches: activeBatches,
		})
	}
	return backlog
}

// RecoverRuntimeWikiStalled releases orphaned Wiki claims (claimed_at IS NOT NULL
// on KBs with 0 live Redis wiki:inflight batch slots) and enqueues immediate
// wake-up triggers so stranded documents resume without waiting 90 minutes.
func (h *SystemHandler) RecoverRuntimeWikiStalled(c *gin.Context) {
	ctx := logger.CloneContext(c.Request.Context())
	if h.runtimeDB == nil || h.runtimeTaskEnqueuer == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Wiki recovery is unavailable"})
		return
	}

	type laneRow struct {
		TenantID uint64 `gorm:"column:tenant_id"`
		TaskType string `gorm:"column:task_type"`
		ScopeID  string `gorm:"column:scope_id"`
	}
	var lanes []laneRow
	if err := h.runtimeDB.WithContext(ctx).
		Model(&types.TaskPendingOp{}).
		Distinct("tenant_id", "task_type", "scope_id").
		Where("scope = ? AND task_type IN ?", types.TaskScopeKnowledgeBase,
			[]string{types.TypeWikiIngest, types.TypeWikiFinalize}).
		Find(&lanes).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to inspect pending wiki queues"})
		return
	}

	var releasedOps int64
	triggeredKBs := 0
	for _, lane := range lanes {
		if lane.ScopeID == "" {
			continue
		}
		activeBatches, redisChecked := service.WikiInflightActiveCount(ctx, h.runtimeRedis, lane.ScopeID)
		if redisChecked && activeBatches > 0 {
			// A live batch is currently running for this KB; do not steal its claims.
			continue
		}
		res := h.runtimeDB.WithContext(ctx).
			Model(&types.TaskPendingOp{}).
			Where("tenant_id = ? AND task_type = ? AND scope = ? AND scope_id = ? AND claimed_at IS NOT NULL",
				lane.TenantID, lane.TaskType, types.TaskScopeKnowledgeBase, lane.ScopeID).
			Update("claimed_at", nil)
		if res.Error != nil {
			logger.Warnf(ctx, "runtime wiki recover release failed for KB %s: %v", lane.ScopeID, res.Error)
			continue
		}
		releasedOps += res.RowsAffected

		payload, err := json.Marshal(service.WikiIngestPayload{
			TenantID:        lane.TenantID,
			KnowledgeBaseID: lane.ScopeID,
			Language:        service.WikiPendingLanguage(ctx, h.runtimeDB, lane.TenantID, lane.ScopeID),
		})
		if err != nil {
			continue
		}
		opts := []asynq.Option{
			asynq.Queue(types.QueueWiki),
			asynq.MaxRetry(10),
			asynq.Timeout(60 * time.Minute),
		}
		if lane.TaskType == types.TypeWikiFinalize {
			opts[2] = asynq.Timeout(30 * time.Minute)
			opts = append(opts, asynq.TaskID("wiki-finalize-"+lane.ScopeID))
		}
		if _, err := h.runtimeTaskEnqueuer.Enqueue(asynq.NewTask(lane.TaskType, payload, opts...)); err != nil {
			if !errors.Is(err, asynq.ErrTaskIDConflict) && !errors.Is(err, asynq.ErrDuplicateTask) {
				logger.Warnf(ctx, "runtime wiki recover enqueue failed for KB %s: %v", lane.ScopeID, err)
				continue
			}
		}
		triggeredKBs++
	}

	c.JSON(http.StatusOK, gin.H{
		"success":       true,
		"released_ops":  releasedOps,
		"triggered_kbs": triggeredKBs,
	})
}
