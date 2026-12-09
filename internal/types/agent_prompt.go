package types

// Kinds of human-in-the-loop prompts an agent run can raise.
//
// Upstream declares these alongside the full persisted-prompt broker, which is
// not ported here. The tool-execution path and its tests only need the identity
// of an answered prompt, so this file carries the kind constants and a minimal
// AgentPrompt value rather than the whole broker.
const (
	AgentPromptKindToolApproval = "tool_approval"
	AgentPromptKindMCPOAuth     = "mcp_oauth"
	AgentPromptKindAskUser      = "ask_user"
)

// AgentPrompt is one prompt raised by an agent run. Only the identity and the
// kind are carried here: the resume machinery that reads Request and Response
// arrives with the assistant work.
type AgentPrompt struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}
