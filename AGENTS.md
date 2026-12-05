# AGENTS.md

业问（Octo）：基于 Tencent/WeKnora 二次开发的企业知识问答产品（fork：`90le/octo-weknora`）。开发已基本完成，项目处于维护期。

## 文档地图

| 主题 | 文档 |
|---|---|
| 产品需求（唯一权威） | [docs/product/requirements.md](docs/product/requirements.md) |
| 架构与 Octo↔WeKnora 边界 | [docs/product/architecture.md](docs/product/architecture.md) |
| 知识运营工作台与运维界面设计 | [docs/product/knowledge-ops.md](docs/product/knowledge-ops.md) |
| 配置、助手与数据源接入 | [docs/product/configuration.md](docs/product/configuration.md) |
| 构建与部署契约 | [docs/ops/deploy.md](docs/ops/deploy.md) |
| 运维手册（生产环境事实） | [docs/ops/runbook.md](docs/ops/runbook.md) |
| 回滚流程 | [docs/ops/rollback.md](docs/ops/rollback.md) |
| 日常维护（备份/恢复/健康检查） | [docs/ops/maintenance.md](docs/ops/maintenance.md) |
| 开发流程：分支/提交/PR/CI/合并 | [docs/workflow/development.md](docs/workflow/development.md) |
| 发布与上线记录 | [docs/ops/releases.md](docs/ops/releases.md) |
| 历史归档（含已冻结的 OCTO-STATUS） | docs/history/ |

## 维护期工作方式（摘要）

- 分支：`feat/*`、`fix/*`、`docs/*`、`perf/*`；提交遵循 Conventional Commits（`type(scope): subject`）。
- 合并：一律经 PR 进 `main`，只用 merge commit；不 squash、不 rebase。
- Lint：golangci-lint 只检查相对合并基线新增的行（`--new-from-merge-base`）；CI 输出按每类问题 3 条、每个 linter 50 条截断，不要按显示数量估算总量，修完先在本地复查再推送。
- 上线：按 [docs/ops/deploy.md](docs/ops/deploy.md) 的备份 → 迁移 → 切换 → 回查 → 记录流程执行；完成后在 [docs/ops/releases.md](docs/ops/releases.md) 记一条。不要再向 `docs/history/OCTO-STATUS.md` 追加内容，它已冻结。
- 不要新建顶层 `OCTO-*.md` 文件：需求进 `docs/product/requirements.md`，架构进 `docs/product/architecture.md`，过程记录进 `docs/ops/releases.md`。

## graphify

This project has a knowledge graph at graphify-out/ with god nodes, community structure, and cross-file relationships.

When the user invokes `$graphify` (or `/graphify` in a host that supports slash commands), use the installed graphify skill or instructions before doing anything else.

Rules:
- For codebase questions, first run `graphify query "<question>"` when graphify-out/graph.json exists. Use `graphify path "<A>" "<B>"` for relationships and `graphify explain "<concept>"` for focused concepts. These return a scoped subgraph, usually much smaller than GRAPH_REPORT.md or raw grep output.
- Dirty graphify-out/ files are expected after hooks or incremental updates; dirty graph files are not a reason to skip graphify. Only skip graphify if the task is about stale or incorrect graph output, or the user explicitly says not to use it.
- If graphify-out/wiki/index.md exists, use it for broad navigation instead of raw source browsing.
- Read graphify-out/GRAPH_REPORT.md only for broad architecture review or when query/path/explain do not surface enough context.
- After modifying code, run `graphify update .` to keep the graph current (AST-only, no API cost).

## Local safety boundary

- Graphify is only a local code-architecture navigation index for this setup.
- For WeKnora, use code-only AST extraction/update; do not semantically ingest project documents, credentials, or media.
- Never push Graphify output to WeKnora's Neo4j, FalkorDB, MCP, or any production/runtime data store.
- Keep `graphify-out/` as a local derived artifact; do not commit it or treat graph edges as proof. Verify source code and tests before changing behavior.

## Octo product and development governance

- [docs/product/requirements.md](docs/product/requirements.md) is the authoritative Octo product requirements document; use `docs/history/OCTO-STATUS.md` for historical status and evidence, and [docs/ops/releases.md](docs/ops/releases.md) for new release records. Keep requirements in one place and link to them from plans and implementation documentation.
- Use a common session-artifact and channel-delivery path; do not add format-specific tools or switches. Reuse existing knowledge-base business permissions and preserve their authorization boundaries.
- A Skill describes a workflow, not authorization. Sandbox execution, Skills, network and delivery must obey the applicable independently granted permissions; legacy Markdown configuration must not silently expand them.
- Do not remove existing tools until replacement coverage, compatibility, migration and rollback are evidenced. Report source checks, automated tests, real end-to-end acceptance and deployment separately; plans are not implemented or deployed features.
- Keep the CLI's confirmation gating for agent / knowledge-base update operations (see `cli/cmd/doc`); do not weaken it in refactors.
