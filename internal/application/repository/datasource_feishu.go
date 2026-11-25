package repository

import (
	"context"
	"errors"

	"github.com/Tencent/WeKnora/internal/types"
)

// ClearFeishuResyncMarker changes only config and refuses a stale snapshot.
// SQLite may hold a JSON column as text or a blob depending on the writer.
func (r *DataSourceRepository) ClearFeishuResyncMarker(
	ctx context.Context, original *types.DataSource, updated types.JSON,
) error {
	query := r.db.WithContext(ctx).Model(&types.DataSource{}).
		Where("id = ? AND tenant_id = ? AND knowledge_base_id = ? AND type = ?",
			original.ID, original.TenantID, original.KnowledgeBaseID, original.Type)
	if query.Dialector.Name() == "sqlite" {
		query = query.Where("CAST(config AS TEXT) = ?", string(original.Config))
	} else {
		query = query.Where("config = ?", original.Config)
	}
	result := query.Update("config", updated)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("data source configuration changed during resync")
	}
	return nil
}
