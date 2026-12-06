# Octo 原生知识助理架构

本文说明 Octo 的现状架构：业务链路、代码分布、改动导航、数据与边界。“目标演进”两节是设计契约，不等于每一项都已上线，交付情况看 [验收台账](../ops/acceptance.md)。页面操作见 [配置指南](configuration.md)。

## 一条业务链路

Octo 原生消息 → WeKnora IM 适配器 → 身份／区域授权 → WeKnora Agent → 原生知识服务与受限业务工具 → 原会话回复。

不需要 OpenClaw 或其他运行时参与。插件源码仅是协议参考，不是依赖。每轮只有一个对话 Agent；解析、向量化等后台模型任务各自按原生配置执行。

## 代码分布

Octo 在上游 WeKnora v0.8.3 的代码上开发，模块路径仍是 `github.com/Tencent/WeKnora`。判断一段代码属于谁，看它在基线 v0.8.3 的树里是否存在。Octo 的改动集中在下面这些位置：

| 位置 | 内容 | 与上游的关系 |
|---|---|---|
| `internal/im/octo/` | Octo 渠道适配器：消息准入、机器人策略、渠道内置 skills。说明见 [模块 README](../../internal/im/octo/README.md) 和 [能力清单](../../internal/im/octo/CAPABILITIES.md) | Octo 新增 |
| `internal/octobusiness/` | 知识业务：问题登记与处理、联系人、报告与订阅、AI 质量复核、运营统计 | Octo 新增 |
| `internal/octointegration/` | 群／子区范围、连接、目录授权和好友校验的集成代码与隔离测试 | Octo 新增 |
| `internal/application/service/`、`internal/application/repository/` | 上游的业务层。Octo 的渠道运行时、沙箱会话和知识业务接入大多落在这里，是改动文件最多的目录 | 上游已有，Octo 大量修改 |
| `internal/sandbox/` | 沙箱执行。`im_policy.go`、`im_docker_budget.go`、`im_session.go` 是 IM 沙箱的资源上限与会话隔离，见 [IM 沙箱](im-sandbox.md) | 上游已有，Octo 增加 |
| `internal/datasource/` | 数据源连接器、服务器文件夹资料空间、源码快照与 Git 缓存，见 [数据源与来源读取](datasources.md) | 上游已有，Octo 增加 |
| `frontend/src/views/integrations/` | 渠道接入、群与子区、联系人和知识运营工作台页面；`ops/` 子目录是工作台 | Octo 新增 |
| `migrations/versioned/`、`migrations/sqlite/` | Octo 的迁移从 PostgreSQL `000119`、SQLite `000037` 开始。上游 v0.8.3 的 PostgreSQL 迁移止于 `000118` | 上游已有，Octo 追加 |
| `deploy/octo/` | Embedding 适配器、沙箱镜像定义和准入插件 | Octo 新增 |
| `skills/executive-pptx/` | PPT 生成技能 | Octo 新增 |
| `tests/octo-agent-eval/` | Agent 问答评测的用例与评分脚本 | Octo 新增 |
| `patches/octo/` | 草稿可见性的补丁与测试 | Octo 新增 |

新增迁移接着当前最大号往下编，PostgreSQL 与 SQLite 成对添加。与上游新版本的关系见 [开发流程](../workflow/development.md)。

## 几条重要链路

下面是定位问题的线索，不是完整调用图。改行为之前以源码和测试为准。

1. **知识文档**：用户上传或数据源选择 → 服务端鉴权与任务 → docreader／解析引擎 → 文档、分块及文件存储 → 嵌入与向量／关键词索引 → 检索、结果过滤与引用。任何一层出错都可能表现为“搜不到”，不要只凭一个状态就重建索引。
2. **GitHub 或本地来源**：先明确知识库授权、来源用途、范围和同步状态。文档入库与源码只读快照是不同用途；来源的建立、授权、同步、删除生成内容各有不同副作用，见 [数据源与来源读取](datasources.md)。
3. **Octo 问答**：消息接入 → 调用者身份及群／子区范围 → 授权知识库与工具 → 检索或源码证据 → 模型生成 → 引用与消息输出。模型输出不能替代服务端权限校验。
4. **设置页**：`/platform/settings` 的路由出口本身为空，唯一的 `Settings` 组件由 platform 外壳挂载。不要在设置路由里再挂一份，改动后要做真实的导航、刷新和菜单交互验收。

## 改动去哪里找

| 修改目标 | 先查位置 |
|---|---|
| 前端入口、路由和权限守卫 | `frontend/src/main.ts`、`frontend/src/router/index.ts`、`frontend/src/stores/` |
| 平台外壳、菜单和设置 | `frontend/src/views/platform/index.vue`、`frontend/src/components/menu.vue`、`frontend/src/views/settings/Settings.vue`、`frontend/src/components/SettingsModalShell.vue` |
| 知识库／文档界面 | `frontend/src/views/knowledge/`，以及 `frontend/src/api/`、`frontend/src/stores/` |
| Octo 业务、工作区和接入页面 | `frontend/src/views/integrations/`、`frontend/src/config/` |
| 服务入口和路由 | `cmd/server/`、`internal/router/`、`internal/handler/`、`internal/middleware/` |
| 业务服务与数据访问 | `internal/application/service/`、`internal/application/repository/`、`internal/types/` |
| 入库、检索与来源 | `internal/datasource/`、`internal/datasource/connector/github/`、`internal/datasource/snapshot/`、`internal/sourceloc/` |
| 模型和向量／重排 | `internal/models/`、`internal/reranking/`、`deploy/octo/embedding-adapter.py` |
| Agent 与回答证据 | `internal/agent/`、`internal/answerevidence/`、`tests/octo-agent-eval/` |
| Octo 与其他 IM | `internal/im/`、`internal/im/octo/`、`internal/octointegration/`、`internal/octobusiness/` |
| 配置、持久化与迁移 | `config/`、`internal/config/`、`internal/database/`、`migrations/` |
| 解析服务 | `docreader/`、`third_party/anydoc-go/`、`internal/infrastructure/docparser/`；不能仅凭 HTTP 健康断言所有格式都能解析 |
| 对外能力 | `mcp-server/`、`internal/mcp/`、`internal/mcpserver/`、`cli/`、`client/` |
| 测试与 CI | 邻近的 `*_test.go`、`*.test.ts`、`*.test.mjs`，以及 `tests/`、`scripts/`、`.github/workflows/` |

有本机代码图谱时先查询它（见根目录 `AGENTS.md` 的 graphify 一节），再核对对应版本的源码、调用者和测试。

## 目标演进：一个知识入口，多种受控证据

公共 Octo 小丘继续由 WeKnora 原生渠道接收。每轮明确区分**原始用户问题**、原生引用、`GROUP.md`／`THREAD.md`、附件和历史摘要；后几项可供模型理解，不得重新决定本轮硬性证据类别或扩大授权。一个问题可同时需要概念说明、当前状态和代码实现，不再要求互斥地只选 `source/release/integration` 中一种。Agent 可以在已授权目录里规划查找顺序；服务端固定查询范围、凭据、快照、调用预算、引用和最终投递。

来源候选先由知识库范围与项目／产品目录缩小，再组合已发布文档 RAG、经审核的 Wiki、固定提交的代码文件，以及与所问渠道相符的发布资料。回答证据按“具体主张 → 实体／仓库 → 来源类型 → 版本与位置 → 查找是否完整”关联。模型读过任意文档不等于全段结论已获证；一次超时、无权或未同步也不等于知识不存在。可以回答已核实的部分并明确剩余边界，不用另一类问题的固定兜底覆盖正确答案。

一个 GitHub 仓库在逻辑上是一条连接：规范仓库、受限凭据、跟踪 ref、固定提交和可复用 manifest。在相同租户／凭据安全域中只获取必要 Git 对象，然后形成独立的**文档投影**（选定 README、说明目录等进入解析／RAG）和**代码投影**（完整允许文本的只读目录及行号引用）。现有两条数据源 ID、知识库索引、权限和删除行为应保持兼容；先复用传输与缓存，再改页面为“一仓库，两种用途”。跨知识库仅可在权限不混用的前提下共享物理对象，查询权和索引仍属各自知识库。图片、Office、PDF 等应有可预览的范围和解析策略；整仓图片不能默认为产品文档。

同步按固定提交列出文件和大小，先预览选取范围，再分批处理变更 blob。单文件有持久状态、有限重试和幂等恢复；文档旧版保持可用，完整清单核验后才推进完整游标，不能把部分失败当作源端删除。查询与管理页分别展示“仓库已获取”“文件已解析”“索引已可检索”、上次完整版本和失败原因。计划按仓库／工作区错峰和限并发，Webhook 只负责提示变更，仍需补偿扫描。GitHub App 可作为组织授权的长期凭据方式；追加多个 PAT 不替代传输和调度改造。

公开群默认只开放经审计的只读知识工具与当前授权的反馈草稿／确认工具。Skills 可教 Agent 如何查证、澄清和表达，但不能赋权；新增 GitHub Issue 或 Loop Task 属于外部写操作，须单独连接、目的地映射、原生身份授权、预览确认、幂等和审计。私人小丘／OpenClaw 可承担较长的资料研究或知识草稿任务，审核后再进入正式知识库；它不成为公共问答的必需中继。

## 目标演进：通用会话产物与受控执行

在现有 WeKnora Agent 和渠道链路上演进会话产物、独立沙箱、Skills 与原会话投递，复用知识业务授权；服务端负责身份、资源范围与发送结果。目标、旧 Markdown 兼容和工具退役条件统一见 [产品需求](requirements.md) 的 R18–R20；候选源码不代表当前生产已部署或真实客户端已验收。当前渠道能力见 [能力清单](../../internal/im/octo/CAPABILITIES.md)。

沙箱文档依赖的候选构建定义位于 [Dockerfile](../../deploy/octo/sandbox-artifacts.Dockerfile) 和 [版本及摘要锁定清单](../../deploy/octo/sandbox-artifacts-requirements.lock)，具体复现步骤见 [沙箱镜像构建说明](../../deploy/octo/SANDBOX-ARTIFACTS.md)。多阶段构建只把安装后的库带入最终镜像；运行沙箱不因此获得联网权限。沙箱的资源上限与会话隔离见 [IM 沙箱](im-sandbox.md)；生产部署状态见 [运维手册](../ops/runbook.md)。

2026-11-03 在独立沙箱 VM 使用合成资料验证候选镜像（当时的测试记录，现行资源上限见 [IM 沙箱](im-sandbox.md)）：分别以 1 CPU／1 GiB 和 2 CPU／2 GiB 运行，生成并重新读取 1,000 段 Word、10,000 行 Excel、12 页 PPT 和 50 页 PDF；两组均完成，cgroup 记录峰值约 62 MiB。此为单容器、小样本结果，不等于大文件或并发容量。现有 VM 为 4 vCPU／6 GiB，四个 2 GiB 容器的上限总和超过其内存；保持现有限额，需扩大时先重新测量并协调并发上限。

## 数据与边界

| 对象 | 权威存储／职责 |
|---|---|
| Bot 凭据 | `octo_connections` 原生 AES-GCM 加密；浏览器只得到配置状态和已验证身份 |
| 渠道凭据 | `im_channels.credentials`：设置了 `SYSTEM_AES_KEY` 时每个字符串值 AES-GCM 加密；读取接口只返回是否已配置，不回显凭据 |
| 渠道／Agent | 原生 `im_channels`、`custom_agents`，负责启停、私聊许可、模型与工具 |
| 群／子区 | `octo_scopes`：工作区、账号、原生群 ID、子区 ID、真实名称、继承／汇总策略 |
| 查询绑定 | `octo_scope_bindings` 引用原生 KB；同工作区多对多，解绑不删库 |
| 维护授权 | `octo_scope_knowledge_grants` 独立授权；解绑查询不撤销维护，页面可显式撤销 |
| 资料与来源 | 原生 KB／文档／数据源、只读源码快照；不再使用外部 JSON 目录索引 |
| 服务器目录 | `local_source_spaces` 是部署批准的物理空间；`local_source_roots` 是平台管理员分给工作区的可读子目录 |
| 问题／联系人／预览 | `octo_knowledge_issues`、事件、联系人、限时操作预览；保存原生来源与真实处理结果 |
| 消息／报告 | `octo_message_inbox` 持久收发状态；`octo_report_schedules`／runs 配合原生任务队列 |

群、子区、私聊的身份与会话范围独立；共享知识不共享对话，也不共享待确认操作。子区知识继承只继承查询权。主群汇总子区问题是另一开关，使用独立的问题读取范围，不扩大知识检索或子区写权限。

「本区成员可提问」按 Bot 和区域独立配置，管理页面会显示本区的知识库查询绑定。开启后，普通成员原生 @ 当前 Bot 即可查询，无需加好友。其他 Bot 还须在提问 UID 白名单中。实时接收漏掉的新消息可以通过 Octo 的区域消息序号补收，入队前使用同一套权限和去重校验。

原生群主／管理员还须具有当前区域的知识维护授权。缺少 `bot_admin` 时不猜测管理员身份；需要测试 Bot 维护时，管理员显式配置维护 Bot 白名单，且该 Bot 必须已在普通 Bot 白名单中并由平台验证确为本群 Bot。白名单不提供全工作区权限。

## Agent 工具与操作

`knowledge_search`、`source_browse`、Wiki 等复用原生授权服务。“Octo 知识业务”开关一次启用配置查询、联系人、问题、维护预览／确认和报告专用工具。它们共用业务服务，模型不再面对混合几十个可选字段的通用入口；模型参数不能指定身份、租户或任意发送目标。正文、群说明、附件均不授予权限。

知识缺口必须有本轮成功检索的服务端证据；检索错误、未检索不能伪装成缺口。问题不清楚先追问。问题状态为待处理、处理中、已解决、已关闭，与文档草稿／发布相互独立。

维护先生成精确预览。确认绑定当前账号、会话、原生用户、操作编号、过期时间和资源版本；别人引用确认命令不会接管操作。群内建库复用当前获准知识库的模型／解析默认值；空白工作区先在原生页面建首个库。共享库的全局删除须在页面核对影响。

GROUP.md／THREAD.md 每轮从当前 Octo 区域读取并带来源及版本进入上下文，不映射到其他运行时工作目录。内置渠道 skills 仅说明当前工具用法，不开放 shell、凭据、通用沙箱或第二个 Agent。

## 消息与报告可靠性

受理后的消息先持久化，再交原生队列。已生成回复保留为待发送结果，发送重试不重跑模型和维护操作。业务登记和确认有独立幂等键。用户／区域会话隔离，默认群回复原生 @ 提问者并引用完整原消息。

普通对话使用文本。生成的报告只使用查询到的登记数据，支持 Markdown／CSV／HTML 的内存文件发送，不读取任意宿主机路径、不自动发布分享。周报另行显式启用，发送前复核渠道、区域绑定及接收人；发送不确定时留下失败状态，不无限重发。

附件发送使用 Octo 官方预签名 GET → 存储 PUT → 原生消息流程，准确传递文件字节数及签名请求头；存储请求不携带 Bot Token 或 Cookie，不跟随重定向。上传前后再次检查报告生成时的权限范围；普通回复附原消息引用，定时报告不伪造被回复消息。上传接口成功和真实群内文件可读是两个验收层次。

## 配置与运维

业务配置在现有 Vue／TDesign 页面完成。Token 不回显；配置 API 使用原生登录和角色门禁。服务器挂载与加密主密钥仍属基础设施。

旧 `DATASOURCE_LOCAL_ROOTS` 一次性导入数据库并记录标记，运行不双读。数据源选当前工作区获准目录；新增普通子目录登记无需重启。禁用目录阻止后续源码读取／同步，已入库 RAG 副本按原生知识生命周期管理。

移除来源、解绑、删资料、删库是不同操作。删除清理可重试；物理文件／索引成功处理后再退休数据库记录，保留恢复线索；绝不删除输入源目录、GitHub 仓库或其他 Bot 数据。
