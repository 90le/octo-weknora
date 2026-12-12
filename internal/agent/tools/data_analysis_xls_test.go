package tools

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type fakeWorkbookReader struct {
	interfaces.KnowledgeService
	received []byte
	response []byte
	err      error
}

func (r *fakeWorkbookReader) ConvertLegacyExcel(_ context.Context, src io.Reader) ([]byte, error) {
	var err error
	r.received, err = io.ReadAll(src)
	if err != nil {
		return nil, err
	}
	return r.response, r.err
}

func syntheticWorkbookReader(t *testing.T) *fakeWorkbookReader {
	t.Helper()
	path := filepath.Join(t.TempDir(), "output.xlsx")
	writeWorkbook(t, path, map[string][][]any{
		"销售": {{"名称", "数量"}, {"苹果", 3}, {"梨", 12.5}},
		"库存": {{"sku"}, {"A-1"}},
	}, []string{"销售", "库存"})
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return &fakeWorkbookReader{response: b}
}

func TestPrepareExcelForDuckDBUsesIsolatedReaderAndCleansUp(t *testing.T) {
	reader := syntheticWorkbookReader(t)
	src := filepath.Join(t.TempDir(), "LEGACY.XLS")
	data, err := os.ReadFile(filepath.Join("testdata", "legacy.xls"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(src, data, 0o600))
	converted, cleanup, err := prepareExcelForDuckDB(t.Context(), reader, src)
	require.NoError(t, err)
	t.Cleanup(cleanup)
	require.Equal(t, data, reader.received)
	require.Equal(t, ".xlsx", filepath.Ext(converted))
	got, err := os.ReadFile(converted)
	require.NoError(t, err)
	require.Equal(t, reader.response, got)
	cleanup()
	require.NoFileExists(t, converted)
	require.FileExists(t, src)
}

func TestLoadFromExcelCannotBypassFailedConversion(t *testing.T) {
	for _, reader := range []*fakeWorkbookReader{
		{err: errors.New("unavailable")},
		{response: []byte("not a workbook")},
	} {
		tool := &DataAnalysisTool{knowledgeService: reader}
		_, err := tool.LoadFromExcel(t.Context(), filepath.Join("testdata", "legacy.xls"), "dataset")
		require.ErrorContains(t, err, "legacy binary .xls")
		require.NotEmpty(t, reader.received)
		require.Empty(t, tool.createdTables)
	}
}

func TestLoadFromExcelReadsLegacyXLS(t *testing.T) {
	tool := &DataAnalysisTool{
		BaseTool: dataAnalysisTool, db: newTestDuckDB(t), sessionID: "test-legacy-xls",
		knowledgeService: syntheticWorkbookReader(t),
	}
	t.Cleanup(func() { tool.Cleanup(context.Background()) })
	schema, err := tool.LoadFromExcel(t.Context(), filepath.Join("testdata", "legacy.xls"), "t_legacy")
	require.NoError(t, err)
	require.Equal(t, int64(3), schema.RowCount)
}
