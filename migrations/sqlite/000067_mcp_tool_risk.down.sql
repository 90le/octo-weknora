-- Upstream Tencent/WeKnora #4490, original migration 000043.
ALTER TABLE mcp_tool_approvals DROP COLUMN observed_risk;
ALTER TABLE mcp_tool_approvals DROP COLUMN risk;
