# AGENTS.md

业问（Octo）：基于 Tencent/WeKnora v0.8.3 二次开发的企业知识问答产品，仓库是公开的 fork `90le/octo-weknora`。开发已基本完成，项目处于维护期。模块路径仍是 `github.com/Tencent/WeKnora`。

## 先读什么

完整索引在 [docs/README.md](docs/README.md)。按任务选：

| 要做的事 | 先读 |
|---|---|
| 第一次接手这个项目 | [上手指南](docs/workflow/onboarding.md) |
| 改需求相关的功能 | [需求地图](docs/product/requirements.md)、[架构](docs/product/architecture.md) |
| 找 Octo 的代码在哪 | 架构里的“代码分布”和“改动去哪里找”两节 |
| 上线、回滚、查生产现状 | [上线流程](docs/ops/release-procedure.md)、[运维手册](docs/ops/runbook.md) |
| 分支、提交、PR、CI | [开发流程](docs/workflow/development.md) |
| 从上游搬修复或功能 | [从上游移植改动](docs/workflow/upstream.md) |

## 代码分布

Octo 专属的包有三个：`internal/im/octo/`（Octo 渠道适配）、`internal/octobusiness/`（知识业务）、`internal/octointegration/`（范围与授权的集成）。Octo 对上游代码的改动大部分在 `internal/application/service/`、`internal/sandbox/`、`internal/datasource/` 和 `frontend/src/views/integrations/`。完整表格和迁移编号规则见 [架构](docs/product/architecture.md)。

## 硬规则

细则在 [开发流程](docs/workflow/development.md)，下面是最容易出错的几条：

- 分支从最新的 `origin/main` 切出，命名为 `<type>/<主题>`，type 与提交类型同一组词（`feat`、`fix`、`docs`、`perf`、`ci`、`chore` 等，全表见开发流程第 1 节）。一个 PR 只做一个主题。提交遵循 Conventional Commits（`type(scope): subject`）。
- 合并一律经 PR 进 `main`，只用 merge commit，不 squash、不 rebase。
- golangci-lint 只检查相对合并基线新增的行。CI 输出按每类问题 3 条、每个 linter 50 条截断，不要按显示的数量估算总量；修完先在本地复查再推送。
- 上线按 [上线流程](docs/ops/release-procedure.md) 执行：备份 → 迁移 → 切换 → 回查 → 记录 → 清理。每次上线和回滚都在 [发布记录](docs/ops/releases.md) 记一条。
- 每次上线和回滚后，在部署机上跑 `deploy/octo/release-clean.sh`：先不带参数看清单，没有问题再用 `--apply`。它只清理构建缓存、停用容器、旧镜像、无容器使用的卷、过期的工作目录和临时文件；正在用的东西一律不碰。环境配置和保留策略在部署机上，改动同时更新 [运维手册](docs/ops/runbook.md)。
- 提交前运行 `python3 scripts/check_docs.py` 和 `python3 scripts/check_octo_identity.py`。装了仓库的 Git 钩子（`./scripts/install-git-hooks.sh`）时，提交前会自动运行；CI 把它们设为必需检查。
- 不整包合并上游。移植上游改动按 [从上游移植改动](docs/workflow/upstream.md) 逐个提交做。
- 产品身份（产品名、标志、界面文案）和 fork 专属的配置写死在代码里，由 `python3 scripts/check_octo_identity.py` 守着。有意改它们时，在同一个提交里更新这份清单。

## 文件与文档

**仓库里不新增说明文件。** 计划、总结、进度、交接、评审、汇报、问答结论，以及一次性的脚本和实验，都不进仓库。需要落盘的临时内容放仓库根目录的 `.scratch/`：它被 `.gitignore` 忽略，`scripts/check_docs.py` 会拒绝提交它，可以随时整个删除。临时要的项目说明直接在对话里给，要文件就放 `.scratch/<主题>/`。

文档只改已有的那几份，位置按 [文档索引](docs/README.md) 的分类表。先在已有文档里加小节；确实放不下才新建，并在同一个 PR 里登记到索引。`scripts/check_docs.py` 会拦下未登记的文件、顶层新增的条目和 `docs/history/` 里的新文件。

任务结束时按这张表更新：

| 这次做了什么 | 更新哪里 |
|---|---|
| 需求或用户可见的行为变化 | [需求地图](docs/product/requirements.md) 和对应的 `docs/product/` 文档；`CHANGELOG.md` |
| 缺陷修复 | 代码和测试；`CHANGELOG.md` 的“修复” |
| 部署方式、运维操作变化 | `docs/ops/` 里对应的文档 |
| 流程或规则变化 | 本文件、`docs/workflow/` |
| 上线或回滚 | [发布记录](docs/ops/releases.md)；没验收完的进 [验收台账](docs/ops/acceptance.md) |
| 新增或移动文档 | [文档索引](docs/README.md) |

- 文档只写现在是什么、该怎么做。已经删掉或不存在的东西不写，发生过的事由 git 历史、`CHANGELOG.md` 和发布记录承担。
- 进度不写进文件：分支、提交和 PR 就是进度。跨会话续做时看 `git status`、`gh pr list` 和 `.scratch/` 里的交接文件。从需求到上线的完整顺序见 [开发流程](docs/workflow/development.md)。
- 现状、规则、记录、历史各归其位，划分见 [文档索引](docs/README.md)。现状文档不写会过期的状态，“已部署”“待验收”写进发布记录或验收台账。
- 仓库是公开的。不把凭据、内网地址、访问方式写进已跟踪文档；生产参数用占位符，指向运维手册里的私有资料对照表。
- 与环境无关的规则、流程和架构写进仓库；某一套环境的取值、访问方式、凭据和证据留在本机。判断方法和例子见 [上手指南](docs/workflow/onboarding.md#4-本机与仓库的边界)。

## 产品与开发治理

- [docs/product/requirements.md](docs/product/requirements.md) 是唯一权威的产品需求文档。需求只写在这一处，计划和实现文档链接过去，不复制。历史状态和证据查 `docs/history/`（已冻结，不再追加）。
- 会话产物和渠道投递走同一条通道，不新增按文件格式区分的工具或开关。复用已有的知识库业务权限，保持它们的授权边界。
- Skill 描述的是流程，不是授权。沙箱执行、Skills、网络和投递必须遵守各自独立授予的权限；旧的 Markdown 配置不能悄悄放大它们。
- 移除已有工具之前，先拿出替代覆盖、兼容、迁移和回滚的证据。源码检查、自动化测试、真实端到端验收和部署要分开报告；计划不等于已实现，也不等于已上线。
- 保持 CLI 对 Agent 和知识库更新操作的确认门禁（见 `cli/cmd/doc`），重构时不要削弱。

## 给开发代理的技能

`.agents/skills/` 里是给在本仓库工作的 AI 代理用的流程技能。它们只指向文档、列出不能跳过的关口，不复制内容：

- `octo-release`：上线。
- `octo-rollback`：回滚。
- `octo-upstream-port`：从上游移植改动。

做这三类事之前先加载对应的技能。宿主不支持 `.agents/skills/` 时，按上面“先读什么”的表读同一份文档。

它们和产品运行时的 Skills 不是一回事：`skills/` 和 `internal/im/octo/plugin-skills/` 是知识助手用的，`cli/skills/` 是 `weknora` CLI 装给使用者的，都不管本仓库的开发流程。

## graphify（本机代码导航）

本机的 `graphify-out/graph.json` 是一份代码知识图谱，含节点、社区结构和跨文件关系。它只在存在时适用：由本机生成，不随克隆传播，也不提交。

用户调用 `$graphify`（或宿主支持的 `/graphify`）时，先加载已安装的 graphify 技能或说明，再做别的。

规则：

- 代码问题先运行 `graphify query "<问题>"`。查两个符号的关系用 `graphify path "<A>" "<B>"`，查单个概念用 `graphify explain "<概念>"`。它们返回局部子图，通常远小于 `GRAPH_REPORT.md` 或直接 grep 的输出。
- `graphify-out/` 下的文件在钩子或增量更新后会变脏，这是正常的，不因此跳过 graphify。只有任务本身是处理过时或错误的图数据，或用户明确要求不用时才跳过。
- `graphify-out/wiki/index.md` 存在时，用它做整体导航，代替直接翻源码。
- 只在做整体架构梳理，或 `query`、`path`、`explain` 给不出足够上下文时，才读 `graphify-out/GRAPH_REPORT.md`。
- 改动代码后运行 `graphify update .`，让图保持最新。它只做 AST 更新，不产生 API 费用。
- graphify 只是本机的代码结构导航索引。图里的边不能当作证据，改行为之前以源码和测试为准。
- 对 WeKnora 只做代码 AST 的提取和更新，不语义采集项目文档、凭据或媒体。
- 不把 graphify 的输出推送到 WeKnora 的 Neo4j、FalkorDB、MCP 或任何生产运行数据存储。
