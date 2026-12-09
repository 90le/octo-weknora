package service

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// The cursor must advance exactly when every failure is one no retry can fix.
// Advancing past a retryable failure loses the document: the source reports no
// change on the next run, so the connector never offers it again.
func TestHasRetryableSyncFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result *types.SyncResult
		want   bool
	}{
		{"nil result", nil, false},
		{"no failures", &types.SyncResult{Total: 3, Created: 3}, false},
		{"only transient", &types.SyncResult{
			Total: 2, Failed: 1, Created: 1,
			FailureCodes: map[string]int{"ingest_failed": 1},
		}, true},
		{"only unknown class", &types.SyncResult{
			Total: 2, Failed: 1, Created: 1,
			FailureCodes: map[string]int{"other": 1},
		}, true},
		{"only unsupported type", &types.SyncResult{
			Total: 2, Failed: 1, Created: 1,
			FailureCodes: map[string]int{"unsupported_file_type": 1},
		}, false},
		{"unsupported plus duplicate", &types.SyncResult{
			Total: 3, Failed: 2, Created: 1,
			FailureCodes: map[string]int{"unsupported_file_type": 1, "duplicate_other_source": 1},
		}, false},
		{"permanent mixed with transient", &types.SyncResult{
			Total: 3, Failed: 2, Created: 1,
			FailureCodes: map[string]int{"unsupported_file_type": 1, "other": 1},
		}, true},
		{"permanent counts match every failure", &types.SyncResult{
			Total: 3, Failed: 2, Created: 1,
			FailureCodes: map[string]int{"unsupported_file_type": 2},
		}, false},
		{"permanent counts fall short of Failed", &types.SyncResult{
			Total: 4, Failed: 3, Created: 1,
			FailureCodes: map[string]int{"unsupported_file_type": 2},
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, hasRetryableSyncFailures(tc.result))
		})
	}
}

// A connector cannot promote its own error metadata into a permanent failure:
// only an outcome this package proved may skip the retry.
func TestConnectorMetadataCannotDeclareAFailurePermanent(t *testing.T) {
	result := &types.SyncResult{Failed: 1}
	recordSyncError(result, types.SyncItemError{Code: "unsupported_file_type", Message: "from the connector"})
	require.Equal(t, map[string]int{"other": 1}, result.FailureCodes)
	require.True(t, hasRetryableSyncFailures(result))
}
