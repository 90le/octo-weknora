package interfaces

import (
	"context"
	"io"
)

// LegacyExcelConverter is optional. Only a reader with an isolated Office
// converter can handle a binary workbook. The caller retains ownership of src.
type LegacyExcelConverter interface {
	ConvertLegacyExcel(ctx context.Context, src io.Reader) ([]byte, error)
}
