package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type refusingEndpointMove struct {
	updateCapturingMCPServices
}

func (*refusingEndpointMove) UpdateMCPService(context.Context, *types.MCPService, map[string]bool) error {
	return types.ErrMCPOAuthEndpointMove
}

func TestUpdateMCPServiceRejectsOAuthMove(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &MCPServiceHandler{mcpServiceService: &refusingEndpointMove{}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/mcp-services/svc-1",
		strings.NewReader(`{"transport_type":"http-streamable"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "svc-1"}}
	c.Set(types.TenantIDContextKey.String(), uint64(7))
	h.UpdateMCPService(c)
	require.Len(t, c.Errors, 1)
	require.Contains(t, c.Errors[0].Error(), "OAuth")
}
