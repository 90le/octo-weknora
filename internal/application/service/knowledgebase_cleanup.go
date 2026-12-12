package service

import (
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// applyKBDeletionPlan keeps Octo's transactional cleanup separate from backend
// selection. The plan includes even soft-deleted documents and tracks shared
// objects by both handle and physical path. FinalizeKnowledgeBaseCleanup retires
// bindings and quota together, only after all physical deletions succeed.
func applyKBDeletionPlan(targets []kbDeleteFileTarget, plan *interfaces.KBDeletionPlan) []kbDeleteFileTarget {
	if plan == nil {
		return targets
	}
	known := make(map[string]bool, 2*len(plan.Resources))
	out := make([]kbDeleteFileTarget, 0, len(targets))
	for _, entry := range plan.Resources {
		resource := entry.Resource
		ref := types.BuildResourcePath(resource.Handle)
		known[ref] = true
		known[resource.PhysicalPath] = true
		if entry.Shared || resource.DeletedAt.Valid || resource.State == types.ResourceStateDeleted {
			continue
		}
		// No ownerIDs: leave bindings in place for transaction finalization.
		out = append(out, kbDeleteFileTarget{path: ref})
	}
	for _, target := range targets {
		if !known[target.path] {
			out = append(out, target)
		}
	}
	return out
}
