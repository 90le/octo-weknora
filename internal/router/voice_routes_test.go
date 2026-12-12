// Package router registers the HTTP API, including voice input.
package router

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/handler"
	sessionhandler "github.com/Tencent/WeKnora/internal/handler/session"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// registerSessionRoutesForVoiceTest builds the smallest router that exercises session
// registration. Tenant is set so a nil config does not log a startup error.
func registerSessionRoutesForVoiceTest(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	g := &rbacGuards{cfg: &config.Config{Tenant: &config.TenantConfig{}}}
	engine := gin.New()
	RegisterSessionRoutes(engine.Group("/api/v1"), &sessionhandler.Handler{}, &handler.MessageSuggestionHandler{}, g)
	return engine
}

// 静态段 /transcriptions 与 POST 树里的 :session_id 通配符共存。
func TestVoiceTranscriptionRouteRegistersBesideSessionWildcard(t *testing.T) {
	var engine *gin.Engine
	require.NotPanics(t, func() { engine = registerSessionRoutesForVoiceTest(t) })
	found := map[string]bool{}
	for _, route := range engine.Routes() {
		found[route.Method+" "+route.Path] = true
	}
	require.True(t, found["POST /api/v1/sessions/transcriptions"])
	require.True(t, found["POST /api/v1/sessions/:session_id/stop"])
}
