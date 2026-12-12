package docparser

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/Tencent/WeKnora/docreader/proto"
)

// ConvertLegacyExcel sends a bounded OLE workbook to the isolated reader
// using the existing authenticated gRPC connection.
func (p *GRPCDocumentReader) ConvertLegacyExcel(ctx context.Context, src io.Reader) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.RLock()
	conn := p.conn
	p.mu.RUnlock()
	if conn == nil {
		return nil, errNotConnected
	}

	limit := getMaxFileSize()
	content, err := io.ReadAll(io.LimitReader(src, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("read binary workbook: %w", err)
	}
	if len(content) > limit {
		return nil, fmt.Errorf("workbook exceeds %d bytes", limit)
	}
	ctx, cancel := context.WithTimeout(ctx, 125*time.Second)
	defer cancel()
	resp, err := proto.NewLegacyExcelClient(conn).Convert(ctx, &proto.LegacyXLS{Content: content})
	if err != nil {
		return nil, fmt.Errorf("isolated workbook conversion: %w", err)
	}
	if len(resp.GetContent()) > limit || len(resp.GetContent()) == 0 {
		return nil, fmt.Errorf("invalid workbook response size %d", len(resp.GetContent()))
	}
	return resp.GetContent(), nil
}
