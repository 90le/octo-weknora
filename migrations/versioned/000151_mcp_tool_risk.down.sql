-- Upstream Tencent/WeKnora #4490, original migration 000126.
ALTER TABLE mcp_tool_approvals DROP COLUMN IF EXISTS observed_risk;
ALTER TABLE mcp_tool_approvals DROP COLUMN IF EXISTS risk;
