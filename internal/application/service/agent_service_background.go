package service

import (
	"context"

	"github.com/Tencent/WeKnora/internal/agent"
	"github.com/Tencent/WeKnora/internal/agent/skills"
	"github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/background"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// backgroundSubmitter is implemented by authorized tools that can bind to
// one session. A matching name alone never grants status or cancellation.
type backgroundSubmitter interface {
	BindBackgroundRun(interfaces.SessionRef, string, interface{ MarkStarted(string) })
}

func (s *agentService) attachBackgroundWork(
	ctx context.Context, engine *agent.AgentEngine, registry *tools.ToolRegistry,
	sessionID, assistantMessageID string,
) {
	// IM work must finish before its turn barrier seals. Neither a shell
	// grant nor a skill grant permits a job to outlive the originating turn.
	if !s.background.Enabled() || sessionID == "" || assistantMessageID == "" || types.HasIMKnowledgeScope(ctx) {
		return
	}
	if _, scoped := types.IMSandboxGrantFromContext(ctx); scoped {
		return
	}
	tenantID, ok := types.SandboxTenantIDFromContext(ctx)
	if !ok || tenantID == 0 {
		return
	}
	ref := interfaces.SessionRef{TenantID: tenantID, SessionID: sessionID}
	run := background.NewRunNotices(ref, s.background.Registry, s.background.Inbox)
	var submitters []string
	for _, name := range tools.RegisteredBackgroundSubmitters(registry) {
		tool, err := registry.GetTool(name)
		if err != nil {
			continue
		}
		if binder, ok := tool.(backgroundSubmitter); ok {
			binder.BindBackgroundRun(ref, assistantMessageID, run)
			submitters = append(submitters, name)
		}
	}
	if len(submitters) == 0 {
		return
	}
	engine.SetBackgroundRun(run)
	pending := func(ctx context.Context) bool {
		return engine.HasPendingInput(ctx, sessionID, assistantMessageID)
	}
	registry.RegisterTool(tools.NewWorkWaitTool(
		s.background.Handler, ref, assistantMessageID, run, pending, submitters,
	))
	registry.RegisterTool(tools.NewWorkCancelTool(s.background.Handler, ref, run))
}

// shellJobSource is the part of *ShellJobService the agent asks about
// availability. Submit is asserted to tools.ShellJobSubmitter at registration.
type shellJobSource interface {
	RemoteAvailable() bool
	LocalAvailable() bool
}

// registerShellExecAsync registers the background shell when this process can
// submit a job. The submitter assertion and the availability check are both
// required. && binds tighter than ||, so the availability disjunction is grouped.
func (s *agentService) registerShellExecAsync(
	ctx context.Context,
	toolRegistry *tools.ToolRegistry,
	executor tools.SandboxCommandExecutor,
	resolver skills.SkillEnvResolver,
	config *types.AgentConfig,
) {
	if _, granted := types.IMSandboxGrantFromContext(ctx); granted || types.HasIMKnowledgeScope(ctx) {
		return
	}
	if s == nil || !s.background.Enabled() || s.shellJobs == nil {
		return
	}
	if submitter, ok := s.shellJobs.(tools.ShellJobSubmitter); ok &&
		(s.shellJobs.RemoteAvailable() || s.shellJobs.LocalAvailable()) {
		toolRegistry.RegisterTool(tools.NewShellExecAsyncTool(submitter, executor, resolver).
			WithEnvCapture(s.skillEnvCapture(config)))
		logger.Infof(ctx, "Registered shell_exec_async tool")
	}
}
