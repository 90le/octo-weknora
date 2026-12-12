package service

import (
	"context"
	"errors"
	"io"

	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// ConvertLegacyExcel reuses this application's authenticated document reader.
// Neither a missing reader nor an older deployment permits local conversion.
func (s *knowledgeService) ConvertLegacyExcel(ctx context.Context, src io.Reader) ([]byte, error) {
	converter, ok := s.documentReader.(interfaces.LegacyExcelConverter)
	if !ok {
		return nil, errors.New("isolated Excel conversion unavailable")
	}
	return converter.ConvertLegacyExcel(ctx, src)
}
