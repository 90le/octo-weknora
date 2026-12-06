# Changelog

业问 Octo（`octo-weknora`）的版本记录。格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [Semantic Versioning](https://semver.org/lang/zh-CN/)。

自 `1.0.0` 起，本文件只记录 Octo fork 的变化；上游 Tencent/WeKnora 的发布历史已归档到 [docs/history/CHANGELOG-upstream.md](docs/history/CHANGELOG-upstream.md)。

## [1.0.0] - 2026-12-05

首个 Octo 独立版本号，版本号于 2026-12-05 设定。上游基线为 Tencent/WeKnora v0.8.3（tag 指向 `3e22822c1`，发布内容截止 `31c605568`）。本条目记录 `main` 相对上游基线的变化，打 tag 之前随每个 PR 追加。

合入 `main` 不等于已经上线。各环境实际运行的构建见 [发布记录](docs/ops/releases.md)，没有验收完的事项见 [验收台账](docs/ops/acceptance.md)。

### 新增

- **Octo IM 渠道**：接入秒针业问与企业微信渠道，提供 Web 端回复桥、人工回复、定时报告和多目标投递。
- **群与 Bot 管理**：支持同群多个 Bot、目录/子区继承、按 Bot 和区域配置，以及附加、移除前的安全校验。
- **原生群聊语义**：要求 Bot 被原生 mention 才响应；群成员无需先加 Bot 好友即可提问；回复绑定原消息、群 ID 与提问者 UID mention。
- **群聊引用附件**：在明确 @ 的消息里引用文件或图片时，只在该轮读取被引用附件（同一 CDN 白名单与 32 MiB 总量限制，不存入知识库）；读取失败如实说明，不猜测内容（PR #186）。
- **通道自愈与运行记录**：WebSocket 原因码 `12` 可配置无限自愈，稳定 `DeviceID` 避免内部自踢；`im_channel_runtime_events` 持久化被踢、断线、恢复和鉴权失败事件（PostgreSQL `000141`、SQLite `000059`）。
- **知识运营工作台（v3–v5）**：问答质量复核、AI 分诊、问题/工单队列、报告中心、归档与回收站、批量处置、私聊复核和运营总览。
- **知识来源与证据链**：GitHub 与本地目录数据源、批量导入、固定版本/Release 证据、来源引用授权快照、Wiki 词条摄取，以及知识图谱/实体关系视图。
- **Agent 与沙箱增强**：授权知识库 `resource://` 读取、图片/OCR 资产检索、文件与图片交付、沙箱权限与会话隔离、桌面端本机能力。
- **品牌与交付**：业问品牌、深色主题与业务蓝主题；许可证和第三方声明随发行包输出；Lite 桌面版发布流程。
- **运维能力**：本地目录同步失败原因回显与自愈、并行同步限流与 VLM 关闭思考、Milvus 中断恢复、数据库迁移保护与一致性备份流程。

### 改进

- 检索、回答证据与来源展示统一到可核验的引用协议，减少无来源断言。
- PR 流程改为 merge commit，补齐格式、lint、前端类型检查、镜像构建和 Octo 守卫检查。
- 文档重构为 `docs/product`、`docs/ops`、`docs/workflow` 与 `docs/history`，README 和 AGENTS 改为 Octo 入口。
- 文档体系整理：文档索引统一到 `docs/README.md`，新增上线流程、验收台账和数据源规格；历史目录的失效链接重新指向现位置。断链、版本号一致性、敏感信息和文档数值的检查进入 CI（`scripts/check_docs.py`）。上游遗留的发布流水线只在 upstream 仓库运行。
- AI 接管支持：产品身份和 fork 专属配置的守卫进入 CI（`scripts/check_octo_identity.py`）；新增上游移植流程和风险报告工具（`docs/workflow/upstream.md`、`scripts/upstream_touch.py`）；`.agents/skills/` 提供上线、回滚和上游移植三个流程技能；提交前钩子自动运行文档和身份检查。
- 接手与边界：新增上手指南（`docs/workflow/onboarding.md`），说明新机器准备、本机与仓库的边界和交接模板；架构补上重要链路和“改动去哪里找”的导航；README 说明 `start_all.sh` 和根目录 Compose 启动的是上游镜像而不是 Octo。`main` 开启分支保护，`Docs check` 和 `Octo identity guard` 为必需检查。钩子脚本固定 LF 换行，本机私有目录登记进 `.gitignore`。
- 文件与文档规则：仓库不新增说明文件，临时内容放被忽略的 `.scratch/`。文档检查增加文件布局一项，拦下未登记的 Markdown、顶层新增的条目、`docs/history/` 里的新文件和被强行加入的忽略文件；规则写在 `AGENTS.md`，并补上“从需求到上线”的顺序和任务结束前的检查。删除无引用的截图和 `docs/poc/`，现行文档去掉历史叙述和会过期的状态。
- 部署模板：`deploy/octo/compose.yaml` 和变量样例 `compose.env.example`，在新环境里编排 Octo 使用的服务集（app、frontend、docreader、PostgreSQL、Redis、Milvus、Neo4j、Embedding 适配器），数据库迁移由一次性服务显式执行。CI 校验配置可解析、使用公共镜像的服务能拉起并健康、迁移能在空库上从零应用；三个自建镜像的启动和完整拉起还没有在真实环境验证。
- 构建与部署、上线流程和回滚流程写明解析器镜像（`docker/Dockerfile.docreader`）的构建方法，以及什么时候要重建、替换和回滚它；运维手册的运行形态和镜像命名补上解析器。
- 增加 Octo 独立版本线与发布记录；根 `VERSION` 成为构建、镜像和桌面端的唯一版本来源。
- 仓库自查：文档里的界面名称、环境变量名和 CI 检查名改为与代码核对，过时的界面名称和解析器文档已改正；CI 补上 `client/` 模块的测试和解析器工作流漏掉的 `packages/` 路径；Lite 发布流程加上超时和按发布分组的并发，工具版本与其它工作流对齐；三个 Octo 工作流补上并发设置；`Makefile` 固定 LF 换行。`main` 加上仓库规则集，只能经 PR 修改。
- 上线流程写明数据源全天同步的环境等不到空闲时怎么切换：经维护者同意，只替换解析器或替换 app 都可以按较窄的条件切换，未处理完的消息和排队解析中的文档仍必须为空，替换 app 后要确认下一次定时同步正常。同时写明新旧解析器镜像的对比方法，以及更换入口容器时新容器要带上旧容器的网络、环境变量和端口。

### 修复

- 把有已知漏洞的依赖升到修复版本：后端 Go 模块、前端、文档解析器、mcp-server，以及上游文档站的依赖锁文件。文档解析器为此从 Python 3.10 升到 3.13，Pillow 升到 13。CI 通过；新旧解析器镜像用真实文档的匿名副本在隔离容器里对比过，去掉每次运行随机生成的图片名后结果一致。解析器的新镜像已于 2026-12-06 上线，见 [发布记录](docs/ops/releases.md)。
- 文档解析器的重连接口 `/system/docreader/reconnect` 改动的是全进程共用的解析器连接，原来工作空间管理员和带相应权限的 API 密钥都能调用。现在只接受系统管理员的登录会话；重连前先验证新地址可达，连不上时保留现有连接；接口响应和审计日志里的地址不再带凭据和路径。来自上游提交 `e4f6a4ce6`。
- 桌面版（`cmd/desktop`）的更新检查和“关于”框原来指向腾讯 WeKnora 仓库：从这个仓库构建的桌面版会把上游的安装包当成更新装上。改为指向本仓库，两处地址登记进身份守卫。
- 知识图谱抽取：模型返回的列表里混有空值或字符串时，原来整批报错，重试后放弃；现在跳过这些项，保留有效的抽取结果。来自上游提交 `ee529b1bf`（Tencent/WeKnora #5308）。
- 知识图谱抽取：模型把结果答成一个没有任何有效对象的数组时（只有几个名字，或一句“无”），原来按失败重试 4 次后进死信，每个分块白耗 4 次模型调用。现在按“这一块没有可抽取的内容”跳过，日志只记数组元素的类型和数量；抽取提示词补上了输出格式和“没有内容时返回空数组”的说明。
- 出站地址安全检查的三处补强，均来自上游：IPv4 转换地址 `::ffff:0:a.b.c.d`（RFC 2765）原来被当成公网地址，现在按其中携带的 IPv4 分类（`2034db081`）；`SanitizeHTML` 截断到 10000 字节时不再切在多字节字符中间（`e5fbe967a`，Tencent/WeKnora #5790）；被禁用的端口在域名解析之前就报出来，解析失败时也能看到真实原因（`dab6b4123`，Tencent/WeKnora #5806）。
- Wiki 整页重写：页面过大时，模型写到输出上限仍写不完，重试几轮后放弃，白耗模型调用，日志里也看不出原因。新增可选上限 `WEKNORA_WIKI_REWRITE_MAX_INPUT_BYTES`（默认 `0`，不启用）：重写的输入超过上限时不再调用模型，日志写明实际字节数，现有页面保持不变。来自上游提交 `b52b4f91d`。
- 构建配方：`scripts/octo_build_recipe.py` 在上游 Dockerfile 加入浏览器技能构建阶段后一直报 `Upstream Dockerfile changed` 退出，按构建文档的命令构建不出应用镜像。现在它按两个安装 Rust 的阶段（浏览器技能、应用构建）校验，并给两个阶段都换上 Rust 镜像源。配方带上了测试，随 `Docs check` 在每个 PR 上运行。
- 带 anydoc 的应用镜像构建：较新的 Rust 稳定版会在 anydoc 静态库里留下 LLVM 比特码段，Go 1.26 拒绝链接这种库，完整构建在编译应用时失败。构建脚本现在在交给 Go 之前去掉静态库里的这些段。来自上游提交 `ad9149dd1`（Tencent/WeKnora #5417）。
- 修复 IM 最终回复缺失、人工回复昵称错误、群消息误触发无关发布兜底等渠道问题。
- 修复本地目录同步中断后不自愈、同步错误原因被吞、异常 Excel 样式导致解析失败等问题。
- 修复知识复核私聊范围归口、引文容错、配额硬上限和重复复核等运营问题。
- 修复通道停止/重连竞态导致的旧连接残留和 leader 锁误删。
- `scripts/start_all.sh` 发现本机没装 Ollama 时，会直接执行官方安装脚本（需要管理员权限，还会建系统服务）。改为先说明再询问；在非交互终端（脚本、CI、代理）里不安装，只提示怎么处理。

### 升级说明

- **版本号变更**：根 `VERSION`、`website-docs/VERSION`、前端和文档站 `package.json`、Helm `appVersion` 统一为 `1.0.0`。这是 Octo 自己的版本线，不再跟随上游 WeKnora 的 `0.8.x`。
- **不是上游 0.8.3 的等价发布**：本版本包含大量 Octo 定制代码和迁移；升级、回滚和数据库操作按 [docs/ops/deploy.md](docs/ops/deploy.md)、[docs/ops/rollback.md](docs/ops/rollback.md) 执行。
- **数据库迁移**：数据库迁移到 PostgreSQL `000141`、SQLite `000059`，其中 PostgreSQL `000119` 起、SQLite `000037` 起是 Octo 在上游 v0.8.3 之后新增的。生产切换前仍须按部署契约备份并单独执行迁移。

[1.0.0]: https://github.com/90le/octo-weknora/compare/v0.8.3...main
