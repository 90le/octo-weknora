package router

import (
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/dig"

	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/octobusiness"
	"github.com/Tencent/WeKnora/internal/octointegration"
)

func TestOctoWorkspaceRoutesKeepAllEndpoints(t *testing.T) {
	c := dig.New()
	for _, provider := range []any{
		func() *octointegration.Handler { return &octointegration.Handler{} },
		func() *octobusiness.Handler { return &octobusiness.Handler{} },
	} {
		if err := c.Provide(provider); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Provide(NewOctoWorkspaceRoutes, dig.Group("workspaceRoutes")); err != nil {
		t.Fatal(err)
	}
	type routes struct {
		dig.In
		Entries []WorkspaceRoutes `group:"workspaceRoutes"`
	}
	r := gin.New()
	guards := &rbacGuards{apiKeyAuthorizer: middleware.NewAPIKeyRouteAuthorizer()}
	if err := c.Invoke(func(in routes) {
		for _, register := range in.Entries {
			register(r.Group("/api/v1"), guards)
		}
	}); err != nil {
		t.Fatal(err)
	}
	expected := gin.New()
	v1 := expected.Group("/api/v1")
	RegisterOctoRoutes(v1, &octointegration.Handler{}, &rbacGuards{})
	RegisterOctoBusinessRoutes(v1, &octobusiness.Handler{}, &rbacGuards{})
	got := map[string]string{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = route.Handler
		if _, ok := guards.apiKeyAuthorizer.Lookup(route.Method, route.Path); ok {
			t.Fatalf("unexpected API-key permission for %s", route.Path)
		}
	}
	if len(got) != len(expected.Routes()) {
		t.Fatalf("unexpected route count %d", len(got))
	}
	for _, route := range expected.Routes() {
		if got[route.Method+" "+route.Path] != route.Handler {
			t.Fatalf("changed handler for %s %s", route.Method, route.Path)
		}
	}
}
