package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/agent"
	"github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/background"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type stubWorkHandler struct{ interfaces.WorkHandler }

func newBackgroundTestEngine(t *testing.T, registry *tools.ToolRegistry) *agent.AgentEngine {
	t.Helper()
	engine := agent.NewAgentEngine(&types.AgentConfig{MaxIterations: 1}, nil, registry, nil, nil, nil, "s", "")
	require.NotNil(t, engine)
	return engine
}

func TestBackgroundWorkIsDisabledWithoutAHandler(t *testing.T) {
	var nilWork *BackgroundWork
	require.False(t, nilWork.Enabled())
	work := NewBackgroundWork(background.NewMemoryActivityRegistry(nil), background.NewMemoryNoticeInbox(nil))
	require.False(t, work.Enabled())
	require.NotNil(t, work.Listeners)
	work.Handler = stubWorkHandler{}
	require.True(t, work.Enabled())
}

func TestAttachBackgroundWorkRegistersNoWorkToolsWithoutASubmitter(t *testing.T) {
	work := NewBackgroundWork(background.NewMemoryActivityRegistry(nil), background.NewMemoryNoticeInbox(nil))
	work.Handler = stubWorkHandler{}
	s := &agentService{background: work}
	registry := tools.NewToolRegistry()
	engine := newBackgroundTestEngine(t, registry)
	ctx := types.WithSandboxTenantID(context.Background(), 7)

	s.attachBackgroundWork(ctx, engine, registry, "s", "m")

	_, err := registry.GetTool(tools.ToolWorkWait)
	require.Error(t, err, "no submission tool is registered, so the run cannot start background work")
	_, err = registry.GetTool(tools.ToolWorkCancel)
	require.Error(t, err)
}

type stubAsyncTool struct {
	tools.BaseTool
	bound bool
	ref   interfaces.SessionRef
	runID string
	marks interface{ MarkStarted(string) }
}

func (s *stubAsyncTool) Execute(context.Context, json.RawMessage) (*types.ToolResult, error) {
	return nil, nil
}

func (s *stubAsyncTool) BindBackgroundRun(
	ref interfaces.SessionRef, runID string, marks interface{ MarkStarted(string) },
) {
	s.bound = true
	s.ref, s.runID, s.marks = ref, runID, marks
}

func TestAttachBackgroundWorkBindsAsyncSubmitter(t *testing.T) {
	tool := &stubAsyncTool{BaseTool: tools.NewBaseTool(tools.ToolShellExecAsync, "", nil)}
	work := NewBackgroundWork(background.NewMemoryActivityRegistry(nil), background.NewMemoryNoticeInbox(nil))
	work.Handler = stubWorkHandler{}
	s := &agentService{background: work}
	registry := tools.NewToolRegistry()
	engine := newBackgroundTestEngine(t, registry)
	registry.RegisterTool(tool)
	ctx := types.WithSandboxTenantID(context.Background(), 7)

	s.attachBackgroundWork(ctx, engine, registry, "s", "m")

	_, err := registry.GetTool(tools.ToolWorkWait)
	require.NoError(t, err, "有提交工具时 work_* 必须注册（D10 静态）")
	require.True(t, tool.bound, "BindBackgroundRun 被调用（D11）")
	require.Equal(t, interfaces.SessionRef{TenantID: 7, SessionID: "s"}, tool.ref)
	require.Equal(t, "m", tool.runID)
	notices, ok := tool.marks.(*background.RunNotices)
	require.True(t, ok, "BindBackgroundRun receives the run's RunNotices")
	require.NoError(t, work.Registry.Add(ctx, tool.ref, interfaces.BackgroundActivity{
		ID: "sj_probe", Kind: "shell", Title: "probe", StartedAt: time.Now(),
	}, time.Minute, 0))
	notices.MarkStarted("sj_probe")
	delivery, err := notices.BeforeFinal(ctx)
	require.NoError(t, err)
	require.Contains(t, delivery.Text, "sj_probe")
}

func TestAttachBackgroundWorkIsANoOpWhenDisabled(t *testing.T) {
	registry := tools.NewToolRegistry()
	engine := newBackgroundTestEngine(t, registry)
	for _, s := range []*agentService{{}, {background: NewBackgroundWork(nil, nil)}} {
		s.attachBackgroundWork(context.Background(), engine, registry, "s", "m")
	}
	require.Empty(t, registry.ListTools())
}

func TestBackgroundWorkRequiresAnAuthorizedWebTurn(t *testing.T) {
	work := NewBackgroundWork(background.NewMemoryActivityRegistry(nil), background.NewMemoryNoticeInbox(nil))
	work.Handler = stubWorkHandler{}
	s := &agentService{background: work}
	ctx := types.WithSandboxTenantID(t.Context(), 7)
	for _, tc := range []struct {
		name             string
		ctx              context.Context
		session, message string
	}{
		{"IM", types.WithIMKnowledgeScope(ctx, []string{"kb"}), "s", "m"},
		{"no tenant", t.Context(), "s", "m"},
		{"no session", ctx, "", "m"},
		{"no message", ctx, "s", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := tools.NewToolRegistry()
			tool := &stubAsyncTool{BaseTool: tools.NewBaseTool(tools.ToolShellExecAsync, "", nil)}
			registry.RegisterTool(tool)
			s.attachBackgroundWork(tc.ctx, newBackgroundTestEngine(t, registry), registry, tc.session, tc.message)
			require.False(t, tool.bound)
			require.Equal(t, []string{tools.ToolShellExecAsync}, registry.ListTools())
		})
	}
}
