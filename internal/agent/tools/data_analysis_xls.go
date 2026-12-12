package tools

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// prepareExcelForDuckDB is only called for OLE input. Never hand it to
// DuckDB or invoke a native converter in the application process.
func prepareExcelForDuckDB(
	ctx context.Context, service interfaces.KnowledgeService, filename string,
) (string, func(), error) {
	converter, ok := service.(interfaces.LegacyExcelConverter)
	if !ok || !strings.EqualFold(filepath.Ext(filename), ".xls") {
		return "", nil, errLegacyBinaryXLS()
	}
	src, err := os.Open(filename)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = src.Close() }()
	data, err := converter.ConvertLegacyExcel(ctx, src)
	if err != nil {
		return "", nil, err
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return "", nil, errors.New("expected an OOXML workbook from the isolated reader")
	}
	out, err := os.CreateTemp("", "weknora-workbook-*.xlsx")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(out.Name()) }
	_, writeErr := out.Write(data)
	if err := errors.Join(writeErr, out.Close()); err != nil {
		cleanup()
		return "", nil, err
	}
	return out.Name(), cleanup, nil
}
