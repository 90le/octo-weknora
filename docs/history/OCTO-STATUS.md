> **本文件已于 2026-12-05 冻结归档**：仅作历史证据保留，不再追加。新上线记录见 [发布记录](../ops/releases.md)；生产环境事实见 [运维手册](../ops/runbook.md)；未完成的验收项见 [验收台账](../ops/acceptance.md)。文内链接已重新指向现行位置；正文里提到的 `OCTO-*.md` 是当时的文件名，对应关系见本目录 [README.md](README.md)。

# 项目进度

## 2026-12-05 Octo 群聊引用文件／图片后 Bot 可读取被引用附件（生产）

- 现象：群里「引用文件 + @ 知识库 Bot」时，Bot 只看到占位，回复「无法查看引用内容」。原因是 [adapter.go](../../internal/im/octo/adapter.go) 只取被引用消息的文本，丢弃其 `url/name/size`，且附件下载只覆盖独立文件消息和富文本内联图片。生产 `octo_message_inbox` 结构复核确认：当日 11:04:57 群聊引用 `.md` 文件的真实 `reply.payload` 为 `type=8`（含 `url/name/size/type/extension`）；既有 `type=14` 富文本消息仅出现过 `text` 与 `image` 块。
- 改动：通过 [PR #186](https://github.com/90le/octo-weknora/pull/186) 合入 `main`（合并提交 `382b35412`，零数据库迁移、无前端改动）。Octo 适配器保留被引用文件／图片（独立 `type` `2`/`3`/`8` 及富文本 `type` `14` 图片、相对 CDN 路径归一化）的 CDN 地址、名称和大小；[service.go](../../internal/im/service.go) 在已通过 `@` 与范围准入的本轮复用原有 `FileDownloader` 与解析（同一 `cdn.deepminer.com.cn` 白名单、32 MiB 总量），作为本轮附件交给模型；被引用文件不存入知识库；下载/解析失败、超限或未提取出内容只如实告知用户，不让整轮失败；只 `@` 不写问题时给出默认问题。群里未 `@` 的文件仍按 R22 丢弃；语音／视频仍不支持。
- **自动化测试与镜像构建**：PR #186 仓库 CI 4 项检查全部通过（`Format, vet, test, and build`、`adapter`、`detect lint modules`、`golangci-lint (.)`）；`desktop-l9fnllu`（`Deploy-Engine`）Linux CGO 下 `go test -count=1 ./internal/im/...` 全包通过；以 `CGO_ENABLED=1`、`GOMODCACHE=/go/pkg/mod`、`-tags anydoc`、`CommitID=382b35412` 编译 `WeKnora`（SHA-256 `8628698fbfeb4cbaecd730288e7607fbf70726818e887326302c2427aa43f0c5`），基于现网已验证运行层叠层构建 `local/octo-weknora-app:octo-quoted-attachment-382b35412-anydoc`（`sha256:5df45b8e04cd2a08ff2b43940420e36bd5fcdd46d0d3b31de1fabeb0321d0af9`），容器内 `ldd` 与 `/go/pkg/mod/github.com/yanyiwu/gojieba@v1.4.7` 校验通过，并在独立隔离 PostgreSQL + Redis 容器完成启动、`/health` 200、`/api/v1/auth/register` 403 与未授权知识库接口 401 验证（验证后清理临时容器）。
- **生产切流与回查**：北京时间 12:09 在 `desktop-l9fnllu`（`Deploy-Engine`）确认 `inbox_active=0`，留存 `/srv/octo-ops-final-staging/compose.before-382b35412.json`（`0600`）与 `pg-before-382b35412.sql.gz`（383M，`gzip -t` 通过，SHA-256 `b3f3e9b91adfde9481acfad58fe5ba17aae1240bc12e00348f579c7ee54d2f4e`）后，仅替换 `app` 容器并重载 `octo-isolated-preview-20261027` 与 `octo-isolated-20261027-frontend-1` Nginx（前端沿用 `local/octo-weknora-ui:octo-ops-final-1addf2fd6`）。回查确认：运行二进制 SHA-256 命中候选（`CommitID=382b35412`、`-tags=anydoc`）、`DISABLE_REGISTRATION=true`、`AUTO_MIGRATE=false`、`OCTO_PRESERVE_DELETING_KNOWLEDGE=true`、`:18080/health` 200、`/` 200、`/api/v1/auth/register` 403、`/api/v1/knowledge-bases` 401、`/api/v1/im-channels/test-id/runtime-events` 401；数据库迁移 `141|f`、知识库 `11`、文档 `849` 完好；启动日志无 panic/fatal，「企业微信」「知识库-小码」「秒针业问」3 个渠道均已初始化在线且 `im_channel_runtime_events` 零异常断连。**本次未向真实 Octo 群外发测试消息，待用户在真实 Octo 群聊中用「引用文件 + @秒针业问」完成端到端验收。**
- **回滚基线**：保留 `/srv/octo-ops-final-staging/compose.before-382b35412.json`、`pg-before-382b35412.sql.gz` 及上一版镜像 `local/octo-weknora-app:octo-ops-final-ff79cec6b-anydoc`（`a699a1ddc0f1`）；无数据库结构迁移，回退仅需恢复 `compose.json` 中的 `app` 镜像、重建 `app` 并重载 Nginx。

## 2026-12-04 Octo 渠道原因码 12 无限自愈、防内部自踢与连接异常持久化记录（生产）

- 在分支 `feat/octo-ops-final`（基于 `ef96d49e7`）提交 `a21e776c2`，解决 Octo WebSocket 收到服务端断开原因码 `12`（`ReasonConnectKick`）后永久停止、必须人工开关渠道恢复的问题，并补齐异常与自愈历史持久化及面板配置：
  - **原因码 12 可配置无限自愈**（[octo_recovery.go](../../internal/im/octo_recovery.go)、[runner.go](../../internal/im/octo/runner.go)、[runtime_status.go](../../internal/im/octo/runtime_status.go)、[types.go](../../internal/im/types.go)、[octo_private_policy.go](../../internal/im/octo_private_policy.go)）：支持在渠道配置中设置 `auto_recover_on_kick`（默认 `true`，存量渠道自动生效）与 `kick_recover_interval_sec`（默认 `15` 秒，范围 `5–300` 秒）；被踢后按设定间隔（+ `0–2s` 抖动）无限自动恢复，真实鉴权失败（401/403、`ErrAuthentication`）与协议错误仍安全停止；调整自愈参数不会打断当前在线连接，若渠道处于 `stopped` 且已启用则保存时自动拉起。
  - **消除内部自踢竞态**（[client.go](../../internal/im/octo/wire/client.go)、[factory.go](../../internal/im/octo/factory.go)、[service.go](../../internal/im/service.go)）：基于 `channelID + bot_uid` 派生稳定 `DeviceID`；停止渠道时将 `s.channels` 摘除与 `finalizeChannelStop` 拆离锁外执行，同步等待旧 WebSocket 退出（上限 3 秒）后再释放 Redis leader 锁与建立新连接，并避免并发覆盖旧状态时误删新实例 leader 锁。
  - **连接异常与恢复记录持久化与面板展示**（[000141_im_channel_runtime_events.up.sql](../../migrations/versioned/000141_im_channel_runtime_events.up.sql)、[000059_im_channel_runtime_events.up.sql](../../migrations/sqlite/000059_im_channel_runtime_events.up.sql)、[runtime_events.go](../../internal/im/runtime_events.go)、[im.go](../../internal/handler/im.go)、[routes_agent.go](../../internal/router/routes_agent.go)、[IMChannelPanel.vue](../../frontend/src/components/IMChannelPanel.vue)）：新增 `im_channel_runtime_events` 表（单渠道保留最近 100 条），记录 `kicked` / `disconnected` / `recovered`（含中断秒数）/ `auth_failed` / `stopped`；渠道列表通过单次批量查询返回近 24h 自愈次数与近 10 分钟被踢次数；新增 `GET /api/v1/im-channels/:id/runtime-events` 供「连接设置」抽屉懒加载时间线，并区分 `reconnecting` 与 `stopped` 告警文案。
- **自动化测试与镜像构建**：Linux CGO（`golang:1.26-bookworm`，`CGO_ENABLED=1`）下 `go test -count=1 ./internal/im/... ./internal/handler/dto ./internal/handler/session ./internal/router/...` 全量通过（含新增 `TestOctoRecoveryPolicyValidationAndSanitization`、`TestChannelRuntimeEventsPersistenceAndSummary`、`TestKickAutoRecoverUsesConfiguredIntervalStableDeviceAndPersistsEvents`、`TestKickStopsWhenAutoRecoverDisabled`）；`node:24-bookworm` 下 `npx tsx --test src/components/imRuntimeDisplay.test.ts && npm run build` 通过并产出 `IMChannelPanel-B7tPPX4H.js`（118.81 kB）；`-tags anydoc` 生产镜像 `local/octo-weknora-app:octo-ops-final-a21e776c2-anydoc`（`sha256:0f0e002d05f23fa1ae1148464686a83fb8393b2f8fc784ecfa337c68a2c750e4`）通过 `go version -m` 与 `ldd` 校验，前端镜像 `local/octo-weknora-ui:octo-ops-final-a21e776c2`（`sha256:c4c52653add52b6d7d3169b3bc05d7d7320aee4e7794b963d2123f01414fe269`）。
- **生产切流与回查**：北京时间 09:43 在 `desktop-l9fnllu`（`Deploy-Engine`）备份 `compose.before-a21e776c2.json` 与 `pg-before-a21e776c2.sql.gz`（299M），事务化执行迁移 `000141`（`schema_migrations` 升至 `141:false`，建表 `im_channel_runtime_events` 与索引），随后切换 `app`、`frontend` 与 `:18080` 预览入口。回查确认：运行二进制命中 `CommitID=a21e776c2`、`/health` 200、`/` 200、`IMChannelPanel-B7tPPX4H.js` 200、`/api/v1/auth/register` 403、`/api/v1/im-channels/test-id/runtime-events` 匿名 401；应用日志无 panic/fatal，「秒针业问」与「企业微信」两个渠道均已初始化在线。本次未人为触发线上踢线演练，待真实运行观察与管理员打开「连接设置」页签目视确认。
- **回滚基线**：保留 `/srv/octo-ops-final-staging/compose.before-a21e776c2.json`、`pg-before-a21e776c2.sql.gz` 及上一版镜像 `local/octo-weknora-app:octo-ops-final-c61671535-anydoc`、`local/octo-weknora-ui:octo-ops-final-1b3ffeecc`；`im_channel_runtime_events` 为纯新增表，旧镜像可直接切回并按需执行 `000141_im_channel_runtime_events.down.sql`。

## 2026-12-03 Octo AI 复核失败根因修复与配额上限放宽（生产）

- 在分支 `feat/octo-ops-final`（基于 `a94a28ef5`）提交热修 `1b3ffeecc`（零数据库迁移），根治线上 49 条 `AI 复核失败` 与配额表单/后端 500 条硬上限限制：
  - **私聊 `scope_id` 统一归口与回退核查**（[quality_worker.go](../../internal/octobusiness/quality_worker.go)、[ops_v4.go](../../internal/octobusiness/ops_v4.go)、[quality_v3.go](../../internal/octobusiness/quality_v3.go)、[ops_v5_agent.go](../../internal/octobusiness/ops_v5_agent.go)）：统一将私聊写入 `octo_quality_reviews.scope_id` 归口为 `""`（此前批量入队/转单写入 `dm:<uid>` 导致后台复核查询 `octo_scopes` 瞬时 `record_not_found` 失败 41 条，并产生 8 对重复行）；`executeQualityReview` 兼容任意历史 `dm:<uid>` 记录；对无显式 `octo_scope_bindings` 的群/子区（如 `ce36431b` 导致 7 条瞬时失败）增加严格同租户+当轮授权库校验的 `runQualityFindingInbox` 回退核查；`enrichQualityV3` 增加重复行确定性合并；批处理升级为 4 路有界并发执行并延长手动扫描上下文至 10 分钟。
  - **引文校验容错**（[quality_analysis.go](../../internal/octobusiness/quality_analysis.go)）：`quoteMatchesExcerpt` 容错 Markdown 粗体/反引号、中英文引号与末尾省略号；新增 `sanitizeQualityEvidence`，过滤局部漂移引文并在结论结构合法时自动附带原文兜底摘录，消除此前 18 条无效重试与 1 条永久失败。
  - **AI 配额与批次上限放宽**（[quality_worker.go](../../internal/octobusiness/quality_worker.go)、[OctoSettingsDrawer.vue](../../frontend/src/views/integrations/ops/OctoSettingsDrawer.vue)、[OctoQualitySplitView.vue](../../frontend/src/views/integrations/ops/OctoQualitySplitView.vue)）：前后端同步将 `per_run` 上限由 `12` 放宽至 `100`、`daily_limit` 上限由 `500` 放宽至 `10,000`，并同步提升后台待处理拉取上限（原硬编码 `Limit(32)`）与智能分流单次入队上限（至 100）。
- **自动化测试与镜像构建**：Linux CGO 下 `go test -count=1 ./internal/octobusiness/... ./internal/router/...` 全部通过（含新增回归用例 `TestQualityReviewFixesAndHighQuotaLimits`）；`node:24-bookworm` 下 `npm ci && npx tsx --test src/views/integrations/ops/useOctoOpsScope.test.ts && npm run build` 4/4 通过，产出 `OctoIssuesPage-CXxIUH1O.js`（195.87 kB）；`-tags anydoc` 生产镜像 `local/octo-weknora-app:octo-ops-final-1b3ffeecc-anydoc`（`sha256:5306efba73b080079ec32068539823ac426da393d7c3c34dc7ea7818e65b3061`）通过 `go version -m` 与 `ldd` 校验，前端镜像 `local/octo-weknora-ui:octo-ops-final-1b3ffeecc`（`sha256:76bb049bc2370a86e15d45fc140f06dd119c4a89df63c9bab70f95cd870f4e6a`）。
- **生产切流与回查**：北京时间 10:46 备份 `compose.before-1b3ffeecc.json` 与 `pg-before-1b3ffeecc.sql.gz`（259M）后切换 `app`、`frontend` 与 `:18080` 预览入口；复查发现全部私聊复核恢复（`done | dm` 由 12 升至 32，0 失败），但 `ce36431b` 历史子区 7 条记录因历史授权列表含后来解绑知识库在 `entry.row` 处返回 `ErrDenied`，遂于 10:52 追加 3 行回退补丁 `c61671535`（应用镜像 `local/octo-weknora-app:octo-ops-final-c61671535-anydoc`，`sha256:c5be089581c9c2e69b3dec354f5b654d684070a58b18b1f440d5fdda73af3e30`，保留 `compose.before-c61671535.json`）并重排该 7 条记录。最终回查确认：运行二进制命中 `c61671535`、`/health` 200、`/api/v1/auth/register` 403、`/api/v1/octo/business/quality/status` 401、`OctoIssuesPage-CXxIUH1O.js` 200、「秒针业问」WebSocket 在线、线上 `failed` 计数清零。回滚可直接切回 `1b3ffeecc` 或 `a94a28ef5` 镜像。

## 2026-12-02 Octo 知识运营分类互斥、AI Agent 智能分流与全链路生命周期升级（生产）

- 在分支 `feat/octo-ops-final`（基于 `b5a837e1d`）完成深度治理与细节升级，核心代码提交为 `a94a28ef5`，继续保持零数据库结构迁移（`140:false`）。交互原型同步升级至 v5 并保留于 [knowledge-ops-v2.html](prototypes/knowledge-ops-v2.html)。
- **后端核心升级**：
  - **全分类严格互斥**：在 [quality_query.go](../../internal/octobusiness/quality_query.go)、[quality_v3.go](../../internal/octobusiness/quality_v3.go) 与 [workbench_v3.go](../../internal/octobusiness/workbench_v3.go) 建立单一真值互斥谓词（`isQualityActive` / `isQualityDismissed` / `isQualityWatching` / `isQualitySeen` / `isQualityLinked` / `isQualityArchived` / `isQualityTrashed` / `isQualityDeleted`），凡标记「无需处理 / 已阅 / 观察中 / 已关联工单 / 已归档 / 回收站 / 彻底移除」的样本严禁泄漏回待关注、AI 建议处理、反复未答、异常/不可读、全部活跃以及总览告警/KPI/热点/主题/相似候选；并移除单区回退旧引擎逻辑，确保单区查询同样具备完整中断态、Agent 轨迹、实名与服务端计数。
  - **私聊后台 AI 复核与规范主题**：修复 [quality_worker.go](../../internal/octobusiness/quality_worker.go) 此前跳过全部私聊（`source_type='dm'`）与重复复核已处置样本的缺陷；升级 [quality_analysis.go](../../internal/octobusiness/quality_analysis.go) 注入租户高频既有业务主题、结构化输出 `confidence` / `issue_kind` / `root_cause` / `suggested_reply` 及容错 JSON/引文提取，并严格落盘 R06 故障边界；在 [quality_query.go](../../internal/octobusiness/quality_query.go) 透出完整持久化 AI 结论，解决「后台已复核但右侧面板不可见」问题。
  - **AI Agent 智能分流与全生命周期接口**：新增 [ops_v5_agent.go](../../internal/octobusiness/ops_v5_agent.go) 与 [ops_v5_agent_test.go](../../internal/octobusiness/ops_v5_agent_test.go)，注册 5 个零迁移管理接口：`GET /quality/status`（实时配额与任务队列）、`POST /quality/run-now`（立即运行一轮 AI 扫描并可选重排失败项）、`POST /quality/agent-triage/preview`（5 桶智能分流预览：自动无需处理 / 观察 / 同根因归并 / 新建工单 / 待复核入队）、`POST /quality/agent-triage/apply`（人工确认后批量落地）、`DELETE /issues/:id`（仅限回收站内工单永久删除并解除问答绑定）。同步扩展问答批量接口支持 `unlink` / `archive` / `trash` / `restore` / `delete`（彻底移除仅限回收站内），扩展问题队列拆分为互斥 5 队列（`open` / `mine` / `done` / `archive` / `trash`）并新增服务端各队列计数、工单元数据编辑（修正标题/R06 类型/描述/期望）以及「办结后自动归档」能力（[service.go](../../internal/octobusiness/service.go)、[issue_batch.go](../../internal/octobusiness/issue_batch.go)、[quality_operations.go](../../internal/octobusiness/quality_operations.go)）。
- **前端与原型全量对齐**：[OctoQualitySplitView.vue](../../frontend/src/views/integrations/ops/OctoQualitySplitView.vue) 升级为两行互斥分类条（待审 / 已分流）+ 实时计数、操作撤销条与处置后自动切下一条、顶部 AI 实时状态胶囊与「AI Agent 智能处理」确认弹窗、行内主题编辑、持久化 AI 结论与建议回复话术一键复制、按队列切换的上下文归档/回收站/恢复/彻底移除工具栏及修复分页双向绑定；[OctoIssuesListView.vue](../../frontend/src/views/integrations/ops/OctoIssuesListView.vue) 与 [OctoIssueDetailView.vue](../../frontend/src/views/integrations/ops/OctoIssueDetailView.vue) 实现互斥 5 队列、一键归档已办结、单条/批量归档回收恢复永久删除、办结自动归档开关及元数据编辑；[OctoWorkbenchView.vue](../../frontend/src/views/integrations/ops/OctoWorkbenchView.vue) 修复「期内已解决」下钻至 `visibility=done`、增加总览直达 AI 扫描/智能分流入口及问答行内快捷「无需处理」；[OctoSettingsDrawer.vue](../../frontend/src/views/integrations/ops/OctoSettingsDrawer.vue) 展示实时 AI 复核队列状态与一键立即扫描。
- **自动化验证与镜像构建**：
  - Go 后端（`local/octo-chat-build:sqlite`，`CGO_ENABLED=1`）：`go test -count=1 ./internal/octobusiness/... ./internal/router/...` 全部通过（含新增 4 组互斥/归档删除/私聊后台复核/Agent 分流端到端测试）。
  - 前端校验：`docs/prototypes/knowledge-ops-v2.html` 内联脚本语法检查通过、`useOctoOpsScope.test.ts` 4/4 通过、全部 8 个知识运营 `.vue` 文件样式规范违规数为 0、`vue-tsc -p tsconfig.app.json --noEmit` 在全部修改文件 0 报错、`node:24-bookworm` 下 `npm ci && npm run build` 成功产出 `OctoIssuesPage-Ddd9jCEN.js`（195.72 kB）。
  - 生产候选镜像：以 `CGO_ENABLED=1` 与 `-tags anydoc` 编译 354M 二进制（`go version -m` 确认 `-tags=anydoc` 与 `CommitID=a94a28ef5`，容器内 `ldd` 全部解析），叠层构建 `local/octo-weknora-app:octo-ops-final-a94a28ef5-anydoc`（`sha256:d7a994aea928ec0ece371dd1fa0c6874f75954ebb8934340f2b5c7b85b09508c`）与 `local/octo-weknora-ui:octo-ops-final-a94a28ef5`（`sha256:89a8aad35952cca89b041889e8b553785765739fd8dcb789962f8df758430d3d`）。
- **生产切换与回查**：北京时间 16:39 在 `desktop-l9fnllu` 备份生产数据库与 Compose 后完成 `app`、`frontend` 与 `:18080` 预览容器切换。回查确认：运行二进制包含 `a94a28ef5`；`/health` 返回 200；注册接口返回 403（`DISABLE_REGISTRATION=true`）；5 个新增管理接口匿名请求全部返回 401；4 个运营路由与 `OctoIssuesPage-Ddd9jCEN.js` 返回 200；应用日志无 panic/fatal，Octo 渠道「秒针业问」WebSocket 正常初始化在线；数据库迁移保持 `140:false`，10 个有效知识库、590 篇有效文档、14 件问题（进行中 4 / 归档 5 / 回收站 5）与 1 条报告运行记录完好；上线后 35 秒内后台 AI 复核引擎已自动接管私聊样本（`dm_reviews` 由 0 增至 8，总复核数由 65 增至 74）并向模型注入真实租户既有业务主题。本次未向真实 Octo 群或个人发送测试消息，未重跑生产文档解析；已登录态浏览器交互验收待运营人员在日常页面使用中确认。
- **回滚基线**：保留切换前 `compose.before-a94a28ef5.json`、逻辑备份 `pg-before-a94a28ef5.sql.gz`（197M）及上一版镜像 `local/octo-weknora-app:octo-ops-final-b5a837e1d-anydoc`（`9f17f7aa71f8`）与 `local/octo-weknora-ui:octo-ops-final-b5a837e1d`（`2f65853bc9b2`），因无结构迁移可直接切回旧镜像。

## 2026-12-02 Octo 知识运营最终原型全功能落地（生产）

- 基于现网基线 `feat/octo-ops-v3`（`a5d15a139`，迁移 `140:false`）新建发布分支 `feat/octo-ops-final`，核心实现提交为 `b5a837e1d`，无新增数据库表或结构迁移。交互原型定稿保留于 [knowledge-ops-v2.html](prototypes/knowledge-ops-v2.html)。
- **后端增量能力**：新增 [ops_v4.go](../../internal/octobusiness/ops_v4.go) 与 [ops_v4_test.go](../../internal/octobusiness/ops_v4_test.go)，零迁移扩展 5 个管理员接口（`POST /issues` 控制台手工建单、`POST /issues/:id/claim` 零联系人协调人认领、`POST /issues/:id/replies/:reply/resolve` 回告送达未确认人工核对、`GET /report-runs/:run` 报告正文与回执详情、`POST /report-runs/:run/deliveries/:deliveryId/resolve` 报告投递送达未确认人工核对）。同步升级总览等长双窗非截断聚合（`Days`、`IssueBuckets`、`Topics`、`Similar`、R06 `SuggestedKind`、知识库维度统计）、列表 `source_type`/`channel_id`/`hint` 筛选与 3 批次聚合 `DerivedHint`，补齐私聊样本 `dm:<uid>` 隔离转单、跨区/私聊批量处置、私聊 AI 按需取证复核及原私聊回复/复测支持。
- **前端四大模块重构**：侧边栏入口统一为「知识运营」并直达总览，顶部标签固定为「总览 → 问答质量 → 问题列表 → 运营报告」（保留所有旧路由与书签兼容）。[OctoScopeBar.vue](../../frontend/src/views/integrations/ops/OctoScopeBar.vue) 支持 `?kbId` 锁定与实时样本覆盖口径弹窗；[OctoWorkbenchView.vue](../../frontend/src/views/integrations/ops/OctoWorkbenchView.vue) 实现告警条与失败复核一键重跑、四张等长双窗 KPI 卡、零联系人闭环流转条、R06 守卫优先决策流、双窗 SVG 趋势图、热点/主题/相似三切页及知识库健康表；[OctoQualitySplitView.vue](../../frontend/src/views/integrations/ops/OctoQualitySplitView.vue) 实现主从分栏与窄屏抽屉、11 筛选项、`J`/`K`/`1`/`2`/`3`/`Esc` 快捷键、独立三列判断链、Agent 轨迹、按需 AI 深度取证、三模式处置与安全批量栏；[OctoIssuesListView.vue](../../frontend/src/views/integrations/ops/OctoIssuesListView.vue)、[OctoIssueDetailView.vue](../../frontend/src/views/integrations/ops/OctoIssueDetailView.vue) 与 [OctoIssueReply.vue](../../frontend/src/views/integrations/OctoIssueReply.vue) 实现 860px 五页签快览抽屉、服务端分页、派生提示筛选、协调人认领、落库复测持久化对照与行内核验、附件/原始资料可读态展示、批量改状态/指定联系人逐项反馈与 `uncertain` 发送锁核对；[OctoReportsCenterView.vue](../../frontend/src/views/integrations/ops/OctoReportsCenterView.vue) 实现当前范围执行报告成稿（MD/HTML/CSV 导出）、4 步服务端预检订阅向导、立即生成一期、历史订阅筛选、完整 Markdown 正文与逐目标失败重试 / `uncertain` 核对。所有运营模块样式已替换为 `--app-*` 设计令牌。
- **自动化验证与构建**：Linux CGO（`golang:1.26-bookworm`）运行 `go test ./internal/octobusiness/... ./internal/router/...` 全部通过；前端 `useOctoOpsScope.test.ts` 4/4 通过、`vue-tsc -p tsconfig.app.json --noEmit` 变更文件 0 报错、`node:24-bookworm` 下 `npm ci && npm run build` 通过（产物含 `OctoIssuesPage-BXECROQ4.js`）；使用 `local/octo-chat-build:sqlite` 以 `CGO_ENABLED=1` 与 `-tags anydoc` 编译 276M 生产二进制，验证 `anydoc` 符号及运行层动态库全部解析。
- **生产切换与回查**：北京时间 15:33 在 `desktop-l9fnllu` 备份生产数据库与 Compose 后，基于现网已验证运行层叠层构建并切换应用、前端及 `:18080` 预览入口至 `local/octo-weknora-app:octo-ops-final-b5a837e1d-anydoc`（镜像 ID `9f17f7aa71f8`）与 `local/octo-weknora-ui:octo-ops-final-b5a837e1d`（镜像 ID `2f65853bc9b2`）。切流后回查：`/health` 返回 200、匿名运营接口（含新增 `POST /issues` 与 `GET /report-runs/:run`）返回 401、注册接口返回 403（`DISABLE_REGISTRATION=true`）、四个运营路由与 `OctoIssuesPage-BXECROQ4.js` 均返回 200；应用日志无 panic/fatal，`AUTO_MIGRATE=false` 与 `OCTO_PRESERVE_DELETING_KNOWLEDGE=true` 维持开启，Octo 渠道「秒针业问」在线；数据库迁移维持 `140:false`，现存 10 个有效知识库、590 篇有效文档、14 件问题、65 条质量复核与 1 条报告运行记录保持完整。本次未向真实 Octo 群或个人发送测试消息，未重跑生产文档解析；已登录态浏览器交互与真实外发回执待运营人员在日常会话中实测验收。
- **回滚基线**：保留切换前 `compose.before-b5a837e1d.json`、逻辑备份 `pg-before-b5a837e1d.sql.gz`（189M）及上一版镜像 `local/octo-weknora-app:octo-ops-v3-a5d15a139-anydoc`（`98035532d3e4`）与 `local/octo-weknora-ui:octo-ops-v3-a5d15a139`（`672e3e65f30e`），因无结构迁移可直接切回旧镜像。

## 2026-11-24「业问」身份答复和产品说明（生产）

- [PR #180](https://github.com/90le/octo-weknora/pull/180) 合并为 `a3b4e3bc2b2b`。快速问答和智能体对单独的产品身份或技术来源问题直接使用业问的固定口径。混合业务问题仍按原有授权、检索和引用链路处理。
- 模型可见的 Skill 目录指引改为 `YEWEN_SKILL_DIR`，已安装脚本可继续使用旧别名。产品说明不再展开上游项目介绍，开源和依赖许可单独可查。
- 隔离环境以最终镜像运行。登录后分别通过快速问答和智能体接口发送 4 条身份问题，8 次流式答复和历史记录均一致。生产回查核对了两个前端和应用镜像、Windows 18080 入口、产品说明、许可证与注册关闭状态。没有向真实 Octo 群投递验收消息。
- 北京时间 09:46 在 `desktop-l9fnllu` 完成切换。后端镜像 `local/octo-weknora-app:yewen-identity-9a91546`（`sha256:56d927031e49faad92cd6be66a26a77838f64b04cceb4e30f80f094953e9d5c4`），前端镜像 `local/octo-weknora-ui:yewen-identity-1514c54`（`sha256:26948c3769e043f552423ba5a88a202a128069f8e3d1d59ba5325f3991030bef`）。合并前最后一个修订只改安装测试断言，运行时代码与候选一致。迁移状态为 `139:false`，数据库、DocReader 和检索服务未重启。
- 回退使用 `/srv/octo-yewen-identity-1514c54/compose.before-identity-9a91546.json`、原应用和前端镜像 `yewen-0429d9f`、`yewen-aae0028`，以及保留的独立前端容器 `octo-preview-before-yewen-identity-9a91546`。回退无需恢复业务数据库。

## 2026-11-23「业问 · 秒针」品牌更新（生产）

- 业问是秒针的企业知识问答产品。Web 登录、工作台、设置和嵌入组件使用 B2「透窗」标志与业问名称。产品说明页交代秒针归属，保留正式开源声明及依赖许可入口。新旧嵌入脚本地址返回相同文件，支持 `Yewen` 和 `WeKnora` 两个全局名称。
- [PR #177](https://github.com/90le/octo-weknora/pull/177) 合并为 `ecd7ec4b4339`，六项仓库检查通过。22 条默认身份正文采用业问及秒针归属，模板 ID 和占位变量沿用原值。隔离 PostgreSQL 的实际登录和提示词模板 API 回读通过。
- 北京时间 17:42 在 `desktop-l9fnllu` 切换应用和两个前端入口。应用镜像 `local/octo-weknora-app:yewen-0429d9f`（`sha256:531aeb55f4b58373a65ddd3f0210c5f48427b55dc5e07bed9d1c3d751a2b5030`）。前端镜像 `local/octo-weknora-ui:yewen-7140075`（`sha256:e5b25cfa48359e772342075cec6d0028e83e4c124bc14ed01b42d92fc753530e`）。发布源码结合了已上线的问题整改功能，沿用许可证版运行层。DocReader、数据库及检索服务的容器进程持续运行。
- Windows 本机入口回读登录、知识库、设置和问题整改路由。两处前端的品牌文件、产品说明、许可证、嵌入脚本及匿名访问控制均通过。注册维持 `DISABLE_REGISTRATION=true`，迁移状态为 `139:false`。两条与旧内置模板逐字匹配的现存提示词已移除本地正文覆盖，继承新内置模板。未发真实渠道消息，未重跑生产解析或真实模型问答。
- 回退资料位于 `/srv/octo-yewen-7140075/`。继续沿用排空检查后，可使用 `cutover.py --restore-prompts` 恢复两条旧内置正文，然后恢复 `compose.before.json` 的应用与前端镜像，以及保留的独立容器 `octo-preview-before-yewen-7140075`。提示词脚本检测到发布后的人工编辑时会中止整个恢复事务。首次发布尝试在更新提示词时触发回退，已回读原版应用、两个前端、Compose 及两条旧正文；修正 SQL 后在临时表验证了正向与恢复操作。
- [PR #178](https://github.com/90le/octo-weknora/pull/178) 合并为 `b1303459049c`。修复 Vue 作用域样式编译后深色横标未切换的问题，增加编译回归测试。最终镜像在隔离环境以真实登录验证了登录、知识库、聊天及设置的浅色和深色版本。
- 北京时间 17:52 两个生产前端更新为 `local/octo-weknora-ui:yewen-aae0028`（`sha256:e04b07d3503f85dfde1c54c7242d4fe00d454cd129be6287c98766acb5994375`）。应用容器沿用 17:42 的实例。Windows 18080 入口回读最终页面和深色横标样式。该前端修复可单独回退，使用 `compose.before-dark-aae0028.json`、`yewen-7140075` 镜像和保留的 `octo-preview-before-yewen-dark-aae0028`。

## 2026-11-23 商务科技蓝（生产）

- 分支 `codex/tech-blue-preview` 基于 `9bd8d5519`。统一登录、知识库、聊天、设置的浅色和深色配色。品牌色、键盘焦点和选中背景使用主题变量。嵌入组件的默认色同步为蓝色，渠道配色优先。
- 用户已验收预览。[PR #174](https://github.com/90le/octo-weknora/pull/174) 合并为 `8710cdb96c54`，前端测试、类型检查、构建和 Docker 镜像检查通过。
- 本地类型检查、生产模式前端构建、四页双主题浏览器验证通过。验证覆盖登录表单、设置页主题切换、按钮颜色与键盘焦点、侧栏选中图标和空输入禁用发送。全量前端测试 1620 通过、1 跳过、6 失败，六项失败均在同一 Windows 环境的原始主线复现。
- `desktop-l9fnllu` 生产使用发布源码 `03cfa76b3cd9`，在现网 `dac24e65f08e` 上合入已验收的配色，保留现网问题整改界面。设备内完整构建卡在依赖下载，使用同一发布源码构建的前端资源和现网 Nginx 运行层，保留了上版 223 个带哈希的静态资源。发布资源在合成数据下通过四页双主题浏览器检查。
- Compose 前端和 Windows 本机 `127.0.0.1:18080` 入口均运行 `local/octo-weknora-ui:tech-blue-03cfa76b`，镜像 ID `sha256:f9b35f5fea79520a110c76aeb729a67f0ea4a60cf5be63a1694699385e46a824`。Windows 回读确认登录、知识库、聊天、设置均返回候选入口资源，匿名知识库请求返回 401。应用容器持续运行，`DISABLE_REGISTRATION=true`，数据库迁移仍为 139、`dirty=false`。本次未重新执行生产登录及问答流程。
- 回滚使用 `/srv/octo-tech-blue-03cfa76b/compose.before.json`、原前端镜像 `local/octo-weknora-ui:dac24e65f08e` 和保留容器 `octo-preview-before-blue-03cfa76b`。只需恢复两个前端入口，无需数据库迁移。

## 2026-11-20 Milvus 中断与本地文件增量恢复（生产）

- 北京时间 11 月 18 日 13:34 至 13:35，etcd 多次记录 `fdatasync` 延迟，最高 2.075 秒。随后租约请求超时，Milvus 于 13:35 退出，退出码为 1。容器未配置自动重启。11 月 19 日 WeKnora 启动时连接失败，此后没有为该进程注册 Milvus 检索引擎。宿主机日志未能定位触发磁盘落盘延迟的具体活动。
- 11 月 20 日使用原生产卷启动 Milvus，保留向量数据。etcd 和 Milvus 的运行容器均已启用 `unless-stopped`，生产 Compose 已保存 Milvus 的重启策略和健康检查。etcd 元数据快照保存在 `recovery/milvus-20261120T082254Z/etcd.db`。
- [PR #170](https://github.com/90le/octo-weknora/pull/170) 合并为 `dbf88b7ec202`，六项仓库检查通过。Milvus 注册与首次连接分离，暂时不可用的连接按冷却时间重试。隔离 Docker 验证同一个应用进程在 Milvus 后启动时恢复连接并成功列出集合。应用启动时处理单实例内存队列遗留的运行记录，独立于自动迁移开关。
- 北京时间 16:53 启用生产后端 `milvus-recovery-startup-20261120`。启动日志记录关闭 3 条中断的同步记录。18080、后端和 Milvus 健康检查通过。前端已使用 `milvus-recovery-final-20261120`。增量同步保留旧版，按版本回收未完成清理的候选。文件状态可区分解析、向量模型与索引故障，并忽略 Office 锁文件。
- 17:00 的 Media Studio 增量任务恢复向量写入。截至 17:54，Milvus 已读回新版报价表 63 条、新版答疑手册 543 条、差异说明 PPT 11 条向量，与当前源文件版本一致。报价表和答疑手册的候选版本等待来源同步发布。报价表的 Wiki 生成经历网关 HTTP 504，耗尽重试后进入 Wiki 失败列表。PPT 还在处理多模态内容。三份候选均未发布。
- [PR #171](https://github.com/90le/octo-weknora/pull/171) 合并为 `dd452b63b471`，三项仓库检查通过。修复扫描期间目录项消失导致整轮中断的问题。Linux 回归测试验证同轮继续处理其余文档，同时保留已入库内容。生产同步中止记录为 `source changed during scan`，具体目录项未确认。候选镜像 `milvus-source-race-20261120` 已构建，当前同步和内存后处理完成后切换。
- 首次后端与前端回退配置保存在 `recovery/compose.before-milvus-startup-20261120T085352Z.json` 和 `recovery/compose.before-milvus-final-20261120T085010Z.json`。

## 2026-11-19 Octo 区域成员提问（生产）

- [PR #168](https://github.com/90le/octo-weknora/pull/168) 合并为 `2ee6c5f12`。群主区与子区独立配置「本区成员可提问」。真人原生 @ 当前 Bot 时按区域成员和知识授权校验。所有提问 Bot 均须在 UID 白名单中。私聊仍使用原有私聊权限。
- 实时漏收的新消息按指定区域的消息序号补收，由现有入队权限和消息 ID 去重。服务端用例覆盖非好友真人、管理员 Bot 无白名单、独立开关、旧消息过滤和重复投递。隔离 PostgreSQL 完成迁移及实际配置接口验收，验证预览、保存和旧版本冲突。按用户要求使用服务端测试，未发送真人验收消息。
- 北京时间 17:13:08 启动生产切换。前后端和 18080 入口为 `operations-aff3dc4b26`，小丘在线，迁移为 `138:false`。现有两个区域保留开启，66 篇文档及查询和维护绑定校验一致。主群无查询绑定，测试子区保留 4 个知识库。
- 保留 `compose.before-member-questions-20261119T091308Z.json`、`postgres.before-member-questions-20261119T091308Z.dump` 和 `octo-member-questions-preview-rollback-20261119T091308Z`。

## 2026-11-19 Octo 群聊原生提及（生产）

- [PR #166](https://github.com/90le/octo-weknora/pull/166) 合并为 `897002777`，候选镜像与合并提交的源码树一致。普通群消息仅在原生 @ 当前 Bot 时入队，引用作为上下文。私聊与确认卡继续使用现有授权。未原生 @ 的旧待处理、处理中和待投递消息停止重试，已投递记录保留。
- 四项仓库检查通过。真实「Octo 小测」测试子区中，引用小测并只 @ 同事的消息未入队，未生成进度卡。两条原生 @ 消息各投递一次，带引用的第二轮沿用同一会话并答出优化阶段的交付物。Octo 网页版引用时会自动填入原生 @，静默用例发送前已移除小测的 @。
- 隔离 PostgreSQL 中三条旧状态消息均转为 `ignored`，投递次数没有增加。服务端测试验证另一用户不能确认或取消发起人的卡片。真实客户端由发起人取消测试卡，卡片关闭且问题列表未增加记录。测试接收端已停止。
- 北京时间 13:01:58 启动生产切换。后端镜像为 `operations-4e0b02a397`，Octo 小丘在线，已登录知识运营接口可用。迁移为 `137:false`，65 篇文档及群／子区绑定校验一致。回退配置为 `compose.before-native-mention-20261119T050158Z.json`。

## 2026-11-19 Octo 历史问题回收（生产）

- [PR #164](https://github.com/90le/octo-weknora/pull/164) 合并提交 `81f87f03996e`。原知识库已删除时，同工作区管理员可以归档、移至回收站或恢复历史问题。保留版本校验和操作审计。隔离 PostgreSQL 复现旧版拒绝，并验证新版三个操作及旧版本请求拦截，仓库检查通过。
- 北京时间 09:54:16 启动生产应用切换，回读 `operations-1229e8388b`。前端仍使用 `operations-3a7cc8b84`，已登录的问题接口可用，Octo 小丘在线，注册关闭。数据库仍为 `137:false`，65 篇文档及用户所指四条问题校验一致。回退配置为 `compose.before-orphan-issue-20261119T015416Z.json`。

## 2026-11-19 Octo 知识运营布局（生产）

- [PR #162](https://github.com/90le/octo-weknora/pull/162) 合并提交为 `325f08d77698`，与候选源码树一致。问答列表使用两行文本摘要，原答展开后继续渲染 Markdown。总览将指标与趋势分区，显示 AI 复核覆盖。问题列表按问题、来源、状态和负责人组织，状态标签完整显示。下钻使用已应用的条件。
- 前端构建和容器检查通过。隔离浏览器核对 640、1280、1440 和 1920 像素宽度，覆盖问答摘要、筛选提交、原答展开、退出复核、批量操作入口、问题归档视图和报告控件。隔离实例已停止，临时测试凭据已撤销。
- 北京时间 09:22:20 启动生产前端切换，18080 与正式前端容器均回读为 `operations-3a7cc8b84`。问题列表、问答质量和运营报告返回 200，已登录的问题接口回查通过。应用容器启动时间一致，「Octo 小丘」在线，注册返回 403。回退保留 `compose.before-operations-layout-20261119T012220Z.json` 与 `octo-layout-preview-rollback-20261119T012220Z`。

## 2026-11-19 Octo 问题复测历史（生产）

- [PR #160](https://github.com/90le/octo-weknora/pull/160) 合并提交为 `0eb74d6959bf`，与发布镜像的源码树一致。问题详情保留复测答复、模型、查阅资料、执行结果和人工结论。复测执行和人工核验按各自发生的时间计入报告，问题状态由维护人员单独更新。操作见 [知识运营](../product/knowledge-ops.md#操作入口)。
- 六项仓库检查通过。隔离 PostgreSQL 验证旧版本兼容、真实模型使用合成 Wiki 复测、重复请求冲突、人工结论持久化和维护报告统计。隔离浏览器刷新后读回复测记录，确认正文粗体和列表正常渲染。真实模型运行沿用「Octo 小测」对应的隔离配置。验收后停止测试容器并撤销临时登录。
- 北京时间 05:41:00 启动在 `desktop-l9fnllu` 的生产切换，应用、前端和 18080 入口均回读为 `operations-3e92e8c16f`，迁移为 `137:false`。已登录的知识运营和问题接口回查通过，三个运营页面返回 200，「Octo 小丘」在线。注册和自动迁移关闭，65 篇文档与群、子区范围校验一致。新功能的真实模型与写入验收在隔离库完成。
- 保留上一版 `operations-fb763e2472` 镜像。回退文件为 `compose.before-operations-20261118T214100Z.json`、`postgres.before-operations-20261118T214100Z.dump` 和 `octo-operations-preview-rollback-20261118T214100Z`。备份归档清单已校验，旧镜像已在迁移后隔离库通过读取检查。

## 2026-11-18 Octo 知识运营（生产）

- 产品和实施设计见 [知识运营](../product/knowledge-ops.md) 与 [权威需求](../product/requirements.md)。工作区管理员可从「知识运营」打开总览、问答质量、问题列表、运营报告。总览按 Octo 已核验区域统计留存的文字问答。持久复核可配置独立模型与预算，人工可批量更新主题、处置和关联问题。问题列表支持批量状态、分派、归档、回收和恢复。
- [PR #157](https://github.com/90le/octo-weknora/pull/157) 合并提交 `c2c66b39e6` 与发布源码树一致。Go、前端、Octo 渠道与范围隔离检查通过。新版在隔离 PostgreSQL 上验证服务端分页、范围、问题版本冲突、归档恢复、后台复核重新打开证据、报告字段诊断和固定快照。旧应用也在升级后的隔离库读回既有问答与问题。
- 使用「Octo 小测」在真实测试子区确认一条审核后的报告和一条带原消息引用及原生 @ 的人工回复。重复请求返回原发送结果。客户端把人工回复归入原消息的折叠会话，报告在原子区时间线可见。
- 北京时间 22:54:23 在 `desktop-l9fnllu` 切换应用、前端和 18080 入口到 `operations-21b6829e8d`，迁移为 `135:false`。已登录的知识运营接口、问题和知识库均返回 200，「Octo 小丘」在线，注册仍返回 403。生产文档 65 篇，群与子区配置校验一致。
- 回退保留 `compose.before-operations-20261118T145423Z.json`、`postgres.before-operations-20261118T145423Z.dump` 和 `octo-operations-preview-rollback-20261118T145423Z`。备份归档清单已校验。此次使用现有文档与索引。
- [PR #158](https://github.com/90le/octo-weknora/pull/158) 合并提交 `346f55ae87`。补齐异常提醒阈值、静默和冷却、专题过滤、历史区间补生成，以及原私聊回复前的实时授权核验。隔离调度实测保存了静默跳过的原因。相同历史区间重复生成读回相同快照。原私聊覆盖自动测试，包含权限撤销后拒绝与原消息引用。真实客户端验收覆盖测试子区。Go、前端、Octo 渠道和范围隔离的仓库检查全部通过。
- 北京时间 23:12:53 切换应用、前端和 18080 至 `operations-fb763e2472`，迁移为 `136:false`。生产总览、问答质量、运营报告页面均返回 200，认证后接口正常，「Octo 小丘」在线，生产文档为 65 篇，群与子区配置校验一致。注册和自动迁移关闭。已停隔离接收器及数据库并撤销测试登录凭据。
- 最近一批的回退保留 `compose.before-operations-20261118T151253Z.json`、`postgres.before-operations-20261118T151253Z.dump`、`octo-operations-preview-rollback-20261118T151253Z`。旧应用已在升级到 136 的隔离库读回原记录。候选镜像与合并树只差测试夹具排版。

## 2026-11-18 Octo 问答质量工作台（生产）

- 工作区管理员从「问题反馈 → 问答质量」按已核验的 Bot、群及子区查看近 14 天的已留存文字问答。每区最多取 250 条候选记录。按相同问法汇总疑似未答，分别显示处理或检索异常、可核查资料线索及当前不可读来源。历史问答以已有结构化证据为准。
- AI 使用该渠道当前配置的模型复核。引用片段须能对照原问、原答或当前资料摘录。建议先保存在发起者的审核草稿中，人工填写核查结论后才能登记，可同时分派给关联知识库联系人。资料或授权变化时需要重新复核，正式问题可沿用原问题复测。
- 在「AN-秒针业务专家-MemoryShare-内部 → bot对话测试专区」使用「Octo 小测」和合成 Wiki 验收。明确问题直接作答，归档期限连续两次缺依据并进入重复筛选。归档合成页后，工作台标出不可读来源，拒绝确认旧证据；恢复后重新分析并在浏览器人工登记、分派。重复确认只返回同一条记录，另一管理员无法代为确认私有建议。补充合成资料后，复测原问题读到了新口径，原问原答和负责人仍可查看。
- [PR #155](https://github.com/90le/octo-weknora/pull/155) 的仓库检查全部通过，合并提交 `3994d7295` 与候选代码树一致。北京时间 21:07:58，`desktop-l9fnllu` 切换应用、前端和 18080 入口至 `quality-review-52e116e4`。生产回查问答质量、问题和知识库接口登录后返回 200，匿名问答质量接口返回 401，注册继续返回 403，「Octo 小丘」在线。生产文档仍为 65 篇，群和子区配置校验一致，迁移仍为 `134:false`，Neo4j 未绑定主机端口。隔离测试接收器已停止。
- 使用上一版应用在同一隔离数据库验证回退可读，新登记的问题及其分派仍可查看。生产回退保留 `compose.before-quality-review-20261118T130758Z.json`、`postgres.before-quality-review-20261118T130758Z.dump` 和前端容器 `octo-quality-review-preview-rollback-20261118T130758Z`，备份已校验归档清单。此次发布没有重跑解析或向量任务。

## 2026-11-18 Octo 小测真实验收与维护工作台（生产）

- 使用 Octo 客户端，在「AN-秒针业务专家-MemoryShare-内部 → bot对话测试专区」以真实原生提及和引用触发「Octo 小测」。独立数据库从生产结构建空库，只加入合成 Wiki 和专用渠道，问答使用线上同款模型。生产 Bot 继续使用原配置。
- 明确指定评估阶段的问法一次得到《雾蓝诊断清单》。阶段不确定时列出两种交付，补充「这次只做优化阶段」后，接续原问题并答《雾蓝行动建议》。
- 引用 Bot 回复提交资料缺口后，客户端展示知识库、问题、预期补充以及「确认」「取消」按钮。确认前问题列表为空；点击后新增一条记录，确认卡显示「问题已登记」和记录编号，数据库保留被引用回复的消息编号。
- 工作台在登记详情展示可核对的原始提问、当时答复和登记描述。复测复用原消息已清理原生提及的问句、当前智能体模型和仍有权使用的关联库，在单独会话中运行。无法追溯原问时不提供复测操作。此批支持智能体模式的群及子区文字问题，复测结论由维护者在处理说明保存。
- 在浏览器打开真实登记「雾蓝签收规则复测」，核对原问与原答、从关联库联系人中分派、点击复测并保存处理说明。合成 Wiki 补充前，复测指出缺少签收角色；只修改该 Wiki 后，复测引用同一说明并答「客户方项目经理签收」，原证据保持一致。隔离验收没有产生文档分块或向量任务，也没有自动关闭问题。
- 验收发现点击卡片后，历史答复和工具结果仍可让模型误把旧预览当作待确认。候选修正 Octo 会话历史的组装，保留用户的提问与补充，排除历史确认命令和旧工具结果。原会话接续新的订单问题时，Bot 只追问决定交付物的阶段；用户补充「只做评估」后，答复《雾蓝诊断清单》，这两轮均未再给出旧确认命令。
- [PR #153](https://github.com/90le/octo-weknora/pull/153) 的五项仓库检查全部通过，合并提交为 `0b39ea2d35b1`。北京时间 19:36（UTC 11:36:53）部署 `workbench-a11fe97d` 应用和前端镜像至 `desktop-l9fnllu`。生产回查问题列表和知识库接口登录后均返回 200，匿名问题列表返回 401，注册返回 403，「Octo 小丘」在线。正式库 65 篇文档、子区范围校验一致，迁移版本为 `134:false`，Neo4j 未绑定主机端口。隔离测试接收器已停止。
- 当天 19:21（北京时间）两个不同 Bot 分别在生产与隔离环境收到 Octo 平台断开码 `12`。应用按当前策略停止接收，未持续重连。发布前已恢复「Octo 小丘」的原渠道并核对配置，平台触发原因待确认。
- 回退保留 `compose.before-workbench-20261118T113653Z.json`、`postgres.before-workbench-20261118T113653Z.dump` 和前端容器 `octo-workbench-preview-rollback-20261118T113653Z`。备份已通过归档清单校验，回退沿用原数据库结构。

## 2026-11-18 Octo 按需追问与反馈确认（生产首批）

- [PR #151](https://github.com/90le/octo-weknora/pull/151) 合并至 `86611c609`。Octo 问答优先使用用户描述、本人会话和授权资料，给出有依据的部分，只追问影响答案或操作的条件。此项加入现有 Agent 运行时指引，也覆盖使用自定义提示词的 Octo 智能体。
- 原生 Octo 问题工具先返回登记预览。复用确认卡与确认命令，在发起人的同一 Bot 和区域复核目标库权限。确认与问题记录在同一事务内提交，保留发起消息和被引用的 Bot 回复编号。缺口预览继续要求当轮的检索与证据满足现有检查。
- 全部仓库检查通过。Linux 定向测试覆盖跨用户与跨区拒绝、权限撤销、未核实缺口、并发重放只产生一条问题记录。含 anydoc 的候选镜像基于上一个运行镜像重新编译应用，独立网络和恢复的 PostgreSQL 中验证 `/health` 200、注册 403、schema `134:false`，隔离运行时未启用任何真实渠道。
- 北京时间 18:23 切换生产后端至 `local/octo-weknora-app:knowledge-quality-f8795dc78`，候选与合并提交代码树一致。原前端资源与迁移文件在此次无变更。生产回查渠道入口 200、已登录知识库列表 200、Octo 运行状态 online、注册 403、匿名知识库访问 401，文档 65 → 65，区域配置校验一致。未重新解析或运行向量任务。
- 回退使用 `compose.before-knowledge-quality-20261118T102316Z.json` 和上一版应用镜像，现有数据库保持兼容。切换前 PostgreSQL 归档 `postgres.before-knowledge-quality-20261118T102316Z.dump` 已验证可列出内容。
- 真实客户端结果见 [小测验收与工作台](#2026-11-18-octo-小测真实验收与维护工作台生产)。后续功能按 [实施顺序](OCTO-PLAN.md#octo-问答质量与反馈处理2026-11-18) 推进。

## 2026-11-18 Wiki 失败任务恢复（生产）

- [PR #149](https://github.com/90le/octo-weknora/pull/149) 已通过仓库检查并合并至 `a56ceb616`。知识库维护者可在「Wiki → 生成任务」查看失败记录、单篇重试或每批重试最多 20 篇，并跟踪排队、生成和发布状态。重试使用当前 Wiki 模型与已有文档分块，延用知识库维护权限。
- 隔离验收覆盖 504 耗尽后重新入队、并发提交去重、持久队列重启恢复，以及两篇合成资料的发布和原文引用。前端浏览器验证单篇、批量操作和自动刷新。Lite 模式的运行状态由持久队列记录，长任务可独立于原解析跟踪显示进度。
- GEO 补跑在摘要和提取阶段先后遇到 504。手动恢复在提取、分类和摘要阶段优先使用同一模型的流式请求，取得完整响应后才采用结果，流式响应不完整则改用原有请求方式。
- `desktop-l9fnllu` 的应用、前端及 18080 入口于北京时间 13:51 切换到 `wiki-retry-stream-map-20261118`。注册、自动迁移保持关闭，Neo4j 维持内部访问。保留 `compose.before-wiki-retry-map-20261118T054836Z.json`、`postgres.before-wiki-retry-map-20261118T054836Z.dump` 和旧预览容器 `octo-wiki-retry-preview-rollback-20261118T054836Z`。应用回退使用旧镜像与 Compose 配置，数据库结构兼容。
- 补跑前复核到 31 篇缺少 Wiki 来源覆盖，其中 GEO 2 篇、素人营销 4 篇、Social Studio 23 篇和 Media Studio 2 篇。先在 GEO 验证两篇全部发布，并从原文接口确认引用可访问，之后才补跑其他库。
- 31 篇缺页全部补齐并逐篇验证原文引用。生产回查的 Wiki 来源覆盖为 GEO 2/2、素人营销 4/4、Social Studio 24/24、Media Studio 35/35，四库的失败、排队和生成中均为 0。Social Studio 的最后 3 篇遇到模型网关 503，自动重试后均已发布。
- 与补跑前备份比较，32 篇曾有 Wiki 失败归档的现有文档及其分块校验值一致。此次补跑只使用已有分块，未重新解析或重跑文档向量。补跑后应用健康检查和 18080 入口通过，注册接口仍返回 403。

## 2026-11-17 Octo 好友私聊与 @ 提问清理（生产）

- [PR #147](https://github.com/90le/octo-weknora/pull/147) 实现实时验证的「创建者和 Bot 好友」。UID 黑名单优先，原白名单保留并可切回，群／子区与自动报告沿用现有授权；切换私聊模式无需重连接收器。保存前可用 UID 核对草稿。
- 「Octo 小测」隔离验收：用真实好友发送一条私聊，收到且只发送了一条回复；不同的非好友账号经 Octo 确认为非好友，由同一接收路径验证拒绝，未进入队列、未发回复。隔离环境只使用合成知识库，未改动正式渠道。
- 采用用户更新后的好友／非好友发布条件；没有新增「解除好友」操作，也未执行真实解除好友验收。模拟平台关系变更的回归仍检查下一条消息被拒、已接受的问答不会继续投递。
- 读取线上截图对应事件的结构，文字和富文本图片均携带原生提及位置。新版从新问答、检索和标题里清理当前 Bot 的路由 @，保留原消息、引用、图片、其他人的 @、普通同名文本和原有命令校验。
- PR 全部检查通过，合并提交为 `799898488`；北京时间 14:55，`desktop-l9fnllu` 应用、前端及 18080 入口切换到 `private-friends-2eb73a5b0`。合并前最后一笔提交只调整测试排版。生产回查确认创建者与好友模式可预览，黑名单和失效知识库判断正常，Octo 接收在线；现有渠道的私聊模式、名单、知识库和群权限未变化。注册、自动迁移仍关闭，Neo4j 无主机端口。
- 回退保留 `compose.before-private-friends-20261117T064431Z.json`、`postgres.before-private-friends-20261117T064431Z.dump` 与 `octo-private-friends-preview-rollback-20261117T064431Z`。新版好友策略在旧应用会拒绝私聊；应用回退使用旧镜像和 Compose 配置，不覆盖生产数据库。

## 2026-11-17 Octo 私聊权限（生产）

- [PR #143](https://github.com/90le/octo-weknora/pull/143) 已合并，主线提交 `cf536f2f8`。`desktop-l9fnllu` 的生产应用、前端及 18080 入口切换至 `private-access-2e0b534be` 镜像；仓库检查通过。
- [需求 R21](../product/requirements.md)：支持关闭私聊、仅已核验创建者、UID 白名单。黑名单优先，私聊知识与工具独立于群／子区。预览复用运行时的 UID 判断规则，保存时复核原配置与草稿，权限修改落库后无需重连。
- 隔离浏览器在合成 Bot 与 UID 样本上完成旧名单读取、创建者与白名单预览、批量加黑、键盘切换工具、保存和重开。PostgreSQL 回读确认名单保留，群提问、维护及工具授权值未变；自动测试用替代接收端验证保存及重新加载均未停止或重建连接。隔离 HTTP 检查通过：拒绝未登录、未开放模式、不存在的渠道、缺少预览及改动后的旧预览。
- 修复旧绑库被删除后无法保存私聊知识范围：生产只读核对确认「Octo 小丘」旧通用绑定及原 3 个私聊绑定均已软删除。候选在隔离样本复现原版 400，验证新选有效知识库后可保存并重开；候选标注不可用选项，可由管理员主动移除，未自动改线上名单或知识范围。
- 生产只读回查：授权 UID、黑名单优先、失效知识库无可用预览令牌、匿名拒绝；渠道和群范围配置与切换前一致，Octo 接收端已在线。未自动调整任何渠道的名单、知识库或模型。注册和自动迁移继续关闭，未开放 Neo4j 端口或重跑向量。真实 Octo 好友关系验收未做，好友模式未开放。
- 旧应用和前端镜像保留，回退文件为 `compose.before-private-access-20261117T032800Z.json`、`postgres.before-private-access-20261117T032800Z.dump`，旧入口容器为 `octo-private-access-preview-rollback-20261117T032800Z`。没有结构迁移，应用回退不覆盖生产数据库。在新版保存过私聊策略的渠道回退到旧应用时拒绝私聊，防止黑名单或工具限制失效。

## 2026-11-17 Octo 切换模型后原对话失败（生产）

- 生产日志（北京时间）11:00:55 在恢复对话附件阶段返回 `octo sandbox: unsafe container: ownership labels`，尚未执行模型请求；11:01:42 识别到已删除的旧会话并换用新会话，11:01:59 回复成功。较早截图时段无应用日志可逐条核对。
- 原因：完整智能体配置的摘要参与沙箱标记，调整模型或思考强度也会改变该标记；旧沙箱校验失败后没有安全的新建路径，附件阶段直接终止问答。
- 修复将回合完整配置检查与沙箱标记分开；新回合确认旧沙箱已停止、隔离与归属符合要求且 SQL 绑定仍有效后，才在需要时更换旧沙箱。原会话、历史和持久附件沿用原存储，不需要删对话。
- Linux 定向测试使用真实回合代码、模拟模型和 Docker：在同一会话保留历史，切换两个模型与高／最大／自动，只有旧沙箱首次更换；同时验证失去授权、绑定缺失或沙箱网络不合规时会拒绝更换。前端类型检查和构建通过。
- [PR #145](https://github.com/90le/octo-weknora/pull/145) 全部仓库检查通过并合并至 `3f8dea55a`。用还原的 PostgreSQL 启动隔离候选，确认 `/health` 返回 200、注册返回 403；隔离环境禁止外连并关闭复制来的渠道接收器，核验后已清理。未在生产发送测试消息或切换现用模型。
- 北京时间 13:06，`desktop-l9fnllu` 生产应用、前端和 18080 入口已切换到 `model-switch-7a55a3c9e`。生产回查：渠道接收在线，私聊预览、黑名单、失效知识库和匿名拒绝符合预期，渠道和群／子区配置摘要一致。注册和自动迁移仍关闭，未重跑向量，Neo4j 仍无主机端口。
- 回退保留 `compose.before-model-switch-20261117T045608Z.json`、`postgres.before-model-switch-20261117T045608Z.dump` 和 `octo-model-switch-preview-rollback-20261117T045608Z`。应用回退使用旧镜像与 Compose 配置，无需用备份覆盖生产数据库。
- 好友模式未开放：独立「Octo 小测」使用用户指定的测试 UID 得到明确的 `not_friend`；尚未完成好友放行及解除好友复测。Octo 普通个人私信检查双向好友，带空间标识的发送路径可按空间成员关系放行；不能用收到私信代替好友核验。现有三种模式继续可用。

## 2026-11-16 实体关系图筛选与边缘扩展（生产）

- [PR #141](https://github.com/90le/octo-weknora/pull/141) 已合并，主线提交 `d9a3f9026`；`desktop-l9fnllu` 的生产应用、前端及 18080 预览均已切换到 `entity-explore-v1` 镜像。
- 实体关系继续共用 Wiki 画布。可叠加选择关系类型和来源文档，关系按类型配色；侧栏可查看关系方向、相关实体、关联片段和原文。扩展标记仅在当前筛选下确认有未显示的关系时出现；未能完整核验的节点单独提示。来源片段仍是关联线索，打开原文沿用现有文档详情。
- App、Go Lint、前端 CI 通过。隔离 Media Studio 浏览器验证搜索、叠加筛选、关系详情、片段和 PPTX 原文；聚焦「秒针 Serving」时提示 4 个可扩展边缘节点，显示的关系线从 12 条增加到 16 条。生产回查返回 353 个实体和 138 条关系；关系类型、文档过滤、扩展探测及来源文档和分块接口通过。
- 正式配置继续关闭注册和自动迁移，匿名请求图谱返回 401，Neo4j 无主机端口；未重跑向量。回退文件为 `compose.before-entity-explore-20261116T054541Z.json` 和 `postgres.before-entity-explore-20261116T054541Z.dump`，旧预览容器为 `octo-entity-explore-preview-rollback-20261116T054541Z`。应用回退使用旧镜像与 Compose 配置，无需恢复生产数据库。

## 2026-11-16 知识库共用图谱界面（生产）

- [PR #139](https://github.com/90le/octo-weknora/pull/139) 合并提交 `cf65a5dd1`。上线镜像为应用 `local/octo-weknora-app:shared-graph-5bbb003`、前端与 18080 预览 `local/octo-weknora-ui:shared-graph-4b70817`；后续提交只改了 Go 检查提出的格式问题。前端保留上一版静态资源。
- Wiki 页面链接与实体关系共用 Wiki 图谱组件、搜索下拉、布局、拖动缩放、邻居探索和详情抽屉。实体关系进入即加载已有概览，下拉用来源文档区分同名实体；点关系读取片段并打开原文。图谱概览与搜索验证可访问来源，仅点详情时取片段正文。关系来源仍是两端实体关联的片段。
- App、Go Lint 和前端 CI 全部通过；定向 Neo4j 集成测试、Wiki 回归、语言字典检查通过。隔离浏览器以 Media Studio 数据验证首屏、搜索「秒针」、展开邻居、点关系和打开 PPTX；匿名与无授权空间四种查询均返回 401／403。生产复查显示 353 个实体、138 条关系，搜索、聚焦、来源文档与分块接口正常。
- 注册关闭、自动迁移关闭、Neo4j 无主机端口，未重跑向量。生产回查 1680 条活动知识，待处理、解析中和同步中均为零。回退保留 `compose.before-shared-graph-20261116T042112Z.json`、`postgres.before-shared-graph-20261116T042112Z.dump` 和 `octo-shared-graph-preview-rollback-20261116T042112Z`。应用回退使用旧镜像与配置，不覆盖生产数据库。

## 2026-11-16 知识库实体关系图（生产）

- [PR #138](https://github.com/90le/octo-weknora/pull/138) 合并提交 `24b9214afe83904e4666282b813739493ecc8898`；部署源码提交 `99ff5bf6f`。生产应用镜像 `local/octo-weknora-app:entity-graph-99ff5bf`，前端和 18080 预览镜像 `local/octo-weknora-ui:entity-graph-candidate-v2`。前端保留了切换前所有 992 个静态资源文件。应用保留 `anydoc` 编译选项。
- 知识库「图谱」新增「实体关系」视图，复用 Wiki 图谱的布局算法，支持搜索、一跳关系、拖动和缩放；Wiki 页面链接仍为独立视图。关系的来源是两端实体关联的片段，不能保证每个片段都直接证明该关系。查看原文打开现有文档详情，尚不定位或高亮精确分块／页码。
- 隔离验收使用线上数据库只读快照和复制到独立图数据库的少量 Media Studio 实际图谱数据；验收专用应用关闭了后台恢复、周期任务和 IM 连接。浏览器完成登录、搜索、选关系、来源和打开 PPTX 文档，拖动和缩放通过。另一个隔离空间的测试账号访问目标图谱返回 403，匿名返回 401，注册返回 403。仓库未报告远端 CI 检查；Linux 定向 Go 测试、前端类型检查、构建及 Wiki 布局／反向链接测试通过。
- 正式切换后以已有授权会话只读验证 Media Studio 搜索：6 个实体、2 条关系、5 个来源片段；来源文档和分块接口均返回 200。页面和健康检查正常，Octo 渠道状态 online，企业微信 WebSocket 日志显示已连接；没有发送实际 IM 测试消息。切换前后活动知识均为 1680，未发现解析、待恢复或待处理任务。注册保持关闭，Neo4j 无主机端口映射；没有重跑向量。
- 回退配置为 `/srv/octo-isolated-20261027/compose.before-entity-graph-20261116T034457Z.json`，旧预览容器 `octo-entity-graph-preview-rollback-20261116T034457Z` 保留。切换前数据库备份 `/srv/octo-isolated-20261027/postgres.before-entity-graph-20261116T034457Z.dump` 已校验可列出归档内容；回退应用版本时应保留切换后产生的数据，不能直接以旧备份覆盖生产数据库。

## 2026-11-10 Octo 群与 Bot 管理（生产）

- [PR #136](https://github.com/90le/octo-weknora/pull/136) 已合并为 `988d622a3`；生产前后端均运行源码提交 `06935907c` 的镜像，和合并提交代码树一致。完整 CI 通过。部署机的上游镜像依赖下载超时；发布使用已验证的运行镜像作为底座，重新编译含 anydoc 的 Go 应用并构建前端，保留旧页面引用的 918 项静态资产。
- 管理入口为「渠道接入 → Octo 群与 Bot」。按群或按 Bot 查询并分页；群详情按主群／子区对照多个 Bot。配置按 Bot 和区域独立保存，子区只继承同一 Bot 的主群查询。服务端预览本区和受影响子区的权限差异，过期预览不允许保存。接入先核验 Octo 访问，移除检查子区和启用的定时报表，知识库和历史记录保留。
- 定向测试覆盖 SQLite、PostgreSQL 和工作区管理员路由权限。浏览器使用模拟 API 验证搜索、分页、双入口、预览保存与接入移除。隔离恢复库以真实管理员 API 验证了双 Bot 继承隔离、仅维护授权、旧预览拒绝、区域移除及知识库反向范围；旧镜像回退读取及 anydoc 代表性转换通过。没有用生产群或 Bot 发消息进行验收。
- 生产回读确认应用、前端、页面及管理员路由正常，匿名管理请求返回 401，注册返回 403。数据库保持 `134:false`，切换前后 1637 条活动知识及既有区域配置校验一致；共有 7 个区域配置，归属 1 个 Bot。已验证数据库备份、文件快照及回退镜像；未改动既有 GitHub 同步检查点或重建知识索引。

## 2026-11-04 Octo 来源复用原聊天页面（生产）

- [PR #132](https://github.com/90le/octo-weknora/pull/132) 合并提交 `1ec14ef77d44d33a9719bd049274059f03c6544c`。生产后端 `local/octo-weknora-app:native-6574a2e`（`sha256:ed145e1e59c43ea861f8c46812b7da67eb90ac5c636399b700249c1cd5ea1f16`），前端 `local/octo-weknora-ui:native-fa408cb`（`sha256:7eea1b1077866332b526db0243bb06fd404b85e10c6734c12d5033e6e9338af0`）。仓库 CI 全部通过。
- Octo 产物来源与 Web 一样打开 `/platform/chat/:sessionID`，复用原消息渲染；上一版独立页面已删除，旧地址重定向。已绑定渠道账户可只读查看对应会话；不变更会话所有权、不开放发送或写入。附件走渠道授权接口，知识引用复核知识库权限；部分无法核验的外部引用不返回，内部工具数据不公开。
- 定向前后端、引用权限、附件、会话切换和隔离 PostgreSQL 测试通过；真实已登录浏览器中的页面和附件体验待用户验收。匿名渠道读取接口返回 401，页面路由和健康检查返回 200，owner 绑定保持 1。
- 切换前活动消息、解析、同步及投递均为零；切换前后活动知识条目均为 1633，数据库 `134:false`，自动迁移关闭，注册返回 403。Compose 回退文件 `/srv/octo-isolated-20261027/compose.before-octo-ops-20261104T061558Z.json`，旧预览容器 `octo-ops-preview-rollback-20261104T061558Z`；原应用及前端镜像保留。知识库文档和索引未修改。

## 2026-11-04 Octo 文件投递与对话来源修复（生产）

- [PR #130](https://github.com/90le/octo-weknora/pull/130) 合并提交 `575d9ccaabe836c516db962b3ad8e04545625f04`。生产后端 `local/octo-weknora-app:fix-cc2d45a`（`sha256:9279f26aee5b869bc46e337d8ba352662e47323ca9b01708b273ff791c6bc84e`），前端 `local/octo-weknora-ui:fix-3bcf250`（`sha256:5cbc838b28507b46b368d02690d549bdf99a455ab3131bfe5edbb1aba00de5d0`）。仓库 CI 全部通过。
- 用户反馈的 PPT 在本轮沙箱中实际生成，但原请求分类不识别 PPT，未启动文件收集投递；模型给出了失效的 sandbox 链接。现在识别 PPT／幻灯片，校验本轮产物并按原授权投递，未确认结果不会伪装成可下载链接。终端非零退出有显式命令失败提示；本轮沙箱以外的旧文件不能凭名称自动恢复。
- Octo 产物来源改为独立聊天式只读页面，定位相应消息；它展示已保存的用户和助手文本，非完整 Octo 历史，也不是允许编辑的 Web 普通会话。渠道绑定权限仍由现有后端校验。
- 定向 IM／Octo／投递测试、Shell 定向测试、前端检查和完整仓库 CI 通过。单独隔离 Go 镜像的完整工具包测试有一项因缺少 Python `ensurepip` 失败；CI 的完整测试已通过。真实 Octo 客户端的 PPT 接收及页面体验等待用户验收。
- 切换前活动消息、解析、同步及投递均为零；切换前后活动知识条目均为 1633，数据库 `134:false`、自动迁移关闭、注册返回 403；健康及绑定只读回查通过。Compose 回退文件 `/srv/octo-isolated-20261027/compose.before-octo-ops-20261104T053059Z.json`，旧预览容器 `octo-ops-preview-rollback-20261104T053059Z`；原应用及前端镜像保留。知识库文档和索引未改动。

## 2026-11-04 产物管理与运行状态（生产）

- [PR #128](https://github.com/90le/octo-weknora/pull/128) 合并提交 `ee01f20d9e44ff0fdc7ebd21a9eb0519b12634e0`；生产后端 `local/octo-weknora-app:ops-5d82aa8`（`sha256:ee20a8057ab918b03a9c14b5f764cf2842267445775997ee865bfe912913f2e8`），前端 `local/octo-weknora-ui:ops-5d82aa8`（`sha256:8c47c5bc1071fd9baf684d5519f875b24f577c1e4523743957cdb6cf2baad7f0`）。CI、定向测试与隔离 PostgreSQL 权限检查通过。
- 产物页支持 Web 和已绑定 Octo 渠道筛选、已加载条目的批量删除、单项安全删除、可见产物逻辑大小统计；统计不是物理磁盘占用。共享引用受到保护，已投递的 Octo 附件不随产物库删除。只有绑定账户可以查看对应渠道的私聊和群聊产物。
- Octo 原生外部消息直达链接缺少可验证契约；定位打开 Web 中已保存的用户／助手文本只读视图，定位到产物消息，不代表完整 Octo 聊天记录。每页重验绑定；会话存在多个渠道映射时拒绝展示。
- 管理员队列页展示 IM 排队、沙箱运行数量及固定类别的准备失败次数；容量不可可靠获得时显示未知，计数在应用重启后重置。真实页面和 Octo 客户端的新增功能验收尚待用户操作。
- 切换前活动消息、解析、同步及投递均为零；切换前后活动知识条目均为 1633，数据库 `134:false`，自动迁移关闭，注册返回 403；绑定账户和应用健康已回读。Compose 回退文件 `/srv/octo-isolated-20261027/compose.before-octo-ops-20261104T040329Z.json`，旧预览容器 `octo-ops-preview-rollback-20261104T040329Z`；旧应用及前端镜像保留。未修改知识库文档或索引。

## 2026-11-04 Octo 渠道产物库（已上线，用户验收待回报）

- [PR #126](https://github.com/90le/octo-weknora/pull/126) 合并提交 `5780f6a13c44cfce31c5314784d56a4b3650209b`；生产后端 `local/octo-weknora-app:binding-v4`（`sha256:a67bb0be4d388ef3c8acaa74c0accb2ed01faf544acca8a3fa224869de5ed5f9`），前端 `local/octo-weknora-ui:binding-candidate-20261103`（`sha256:78c53fa2a329d1af2f8e15429f1dc0031414df72a7d51111141fd935dfb8676d`）。全部 CI 通过。
- 切换前无活动消息、解析或投递；PostgreSQL 备份 `/srv/octo-isolated-20261027/postgres.before-binding-20261103T164422Z.dump` 经归档读取及 SHA-256 校验，Compose 备份 `/srv/octo-isolated-20261027/compose.before-binding-20261103T164422Z.json`；保留预览回退容器 `octo-binding-preview-rollback-20261103T164422Z`。数据库从 133 升至 `134:false`，新旧版本与注册禁用的隔离回退演练通过；生产知识库条目保持 1633，未重建索引。
- 已将 Octo 小丘绑定到 `owner@weknora.local` 并写入审计。生产只读数据库验证该绑定可匹配 12 条已有渠道产物；首页、设置页和健康检查返回 200，注册关闭。此结果不是浏览器下载、真实 Octo 消息或用户体验验收；这些仍待用户确认。先前签发的匿名链接仍按其自身有效期生效，无法仅凭旧链接区分原用途；普通旧文件代理在缺乏可确认资源来源时可能被拒绝。

- 本地候选增加已绑定 Web 用户对同租户 Octo 渠道私聊、群聊产物的列表与专用下载／预览入口；历史映射仍按渠道授权，未绑定或撤销后拒绝。普通会话权限未因此放宽，IM 产物不提供删除操作；原 Web 产物路径保留。绑定 API／迁移及 `/files` 来源检查由其他代理负责，需整体验收。
- 后端定向测试、SQLite 迁移测试、相关服务层回归、前端类型检查及 PostgreSQL 身份退休测试均在隔离环境通过。上线前发现的未绑定资源和身份变化历史访问问题已修复并验证；旧式匿名签名链接的限制见上文。

## 2026-11-03 Octo 文件记录与沙箱诊断（分阶段）

- [PR #124](https://github.com/90le/octo-weknora/pull/124) 已上线第一批：通用文本附件发送成功后纳入 IM 消息产物记录，清理沙箱链接残留与 ZIP 文案；沙箱准备失败记录固定阶段及安全原因分类。后端 `local/octo-weknora-app:channel-ux-23c`，前端 `local/octo-weknora-ui:channel-ux-23c`。生产切换前后知识条目均为 1633，注册 403，迁移 `133:false`；保留原镜像与配置回退点。
- 用户此前复测私聊 Word 和群聊 Excel 并发成功，不能证明 20:58 降级根因；旧日志未保存详细失败原因。用户确认第一批版本私聊 Markdown、群聊 SVG 附件及回复正常；生产数据库回读到本轮 `.md`、`.svg` 产物记录。群聊截图中的相邻重复来源去重已随 PR #126 上线，真实消息复测待确认。
- 用户确认 `owner@weknora.local` 应绑定「Octo 小丘」，并能查看该渠道的私聊和群聊产物。该功能已于上述版本上线，真实界面及下载验收仍待回报。
- 旧 Markdown 权限当前关闭；通用文本文件工具保留。旧工具别名和旧配置兼容仍在，尚未确认所有历史调用和其他渠道均可安全移除，不得误称已删除。

## 2026-11-03 Octo SVG 文件投递兼容（生产）

- [PR #121](https://github.com/90le/octo-weknora/pull/121) 已合并；生产后端为 `local/octo-weknora-app:file-fix-d9f62`，镜像 ID `sha256:8616586e9d60e4c41eb958542d877759b761e67cce72745557211c0724063b8a`，前端沿用原版本。候选构建基于原生产运行层，仅替换后端二进制。
- 当前 Octo 对 SVG 预签名返回文件类型不支持，ZIP 预签名通过。代码仅对明确的类型拒绝和可验证的 SVG 使用单文件 ZIP 回退，告知实际附件名；平台禁止类型、其他未支持格式和大小限制仍可能阻止发送。失败或状态未知时不保留误导性的沙箱下载链接。
- 针对性 IM／Octo 测试及仓库检查通过；隔离 PostgreSQL 候选健康检查通过、注册接口返回 403。生产切换前后未删除知识或重建索引，未删除的知识条目均为 1633，迁移 `133:false`、自动迁移关闭、注册关闭；原后端镜像和配置备份保留。用户确认真实 Octo 私聊收到 ZIP，解压后 SVG 可正常打开；线上投递账本记录 ZIP 已发送。

## 2026-11-03 Octo 通用产物与受控沙箱（生产）

- PR [#118](https://github.com/90le/octo-weknora/pull/118) 已合并到 `19b017d26d356e5b21224e2a01a912f413f8091a`，全部仓库检查通过。生产后端为 `local/octo-weknora-app:general-candidate-021ec7`，入口前端为 `local/octo-weknora-ui:general-candidate-374db7`；后端镜像包含 PostgreSQL 132／133 和 SQLite 50／51 的迁移文件。
- 生产先备份并校验数据库，再执行 132→133 增量迁移。切换前后未删除知识数据或重建索引，未删除的知识条目均为 1633；`AUTO_MIGRATE=false`、`DISABLE_REGISTRATION=true`，注册接口返回 403。应用健康和设置页路由返回 200，Octo 渠道运行时已初始化，启动日志未观察到注册重试、重连或停止。
- Octo 小丘的文件投递、沙箱终端与 Skill 开关已开启，旧 Markdown 权限仍保留。当前没有安装 Skill，不能宣称已有 Skill 可执行；终端及通用文件的真实 Octo 客户端验收仍待用户反馈。沙箱无网络、无宿主机挂载，工作区只在本轮保留；浏览器和 MCP 不随此授权开启。
- 合成数据库测试证明 `AUTO_MIGRATE=false` 时旧版／新版／旧版可在迁移后启动且原有测试消息保留；回退旧版前仍须检查文件账本中的未决发送。具体配置备份与旧入口容器记录保存在本机运维资料。

## 2026-11-03 Octo 通用产物与受控沙箱（切换前候选记录）

- 候选代码整合通用文件投递、渠道终端与 Skill 独立授权、旧 Markdown 权限兼容及文件发送账本。原会话授权在执行和发送时复核；不会自动发送整个沙箱输出目录。尚未宣称真实 Octo 客户端验收或生产上线。
- 使用隔离构建环境完成相关 Go 竞态测试和前端类型检查；此前发现的群聊临时文件误选已修复并通过针对性测试。候选容器与数据库迁移的最终提交仍需复核。
- 在隔离 PostgreSQL 合成库完成 132→133 增量迁移：关闭自动迁移时，旧版、新版、旧版应用依次启动成功，原有合成消息保留，注册均返回 403。回滚旧应用前仍须核查文件账本的未决发送；不要自动删除账本或恢复整个数据库。
- 在独立沙箱 VM 上验证了 Word、Excel、PPT、PDF 生成及读取、只读根目录、限额工作区、同轮多命令和容器停止后的临时文件清理。当前每容器上限 1 CPU／1 GiB；样本不代表大文件或并发容量。尚未以本次候选代码完成真实 Octo 收发验收。
- 切换前生产应用为 `octo-markdown-90126828`，数据库 `132:false`，注册关闭。用户数据和索引保持原状。Octo Agent 已选沙箱但无已安装 Skill，允许 Skill 不代表已有可用 Skill。
- 当时的剩余步骤包括最终代码验证、备份、增量迁移、镜像切换及客户端验收；完成情况见上方生产记录。

## v0.8.3 升级候选（历史记录）

- 当时上游 v0.8.3 已与 Octo 定制功能合并，生产切换尚未执行。
- PostgreSQL 旧编号与上游迁移存在冲突；迁移保护与恢复边界见 [部署契约](../ops/deploy.md)。不得仅凭版本号重置数据库。
- 在隔离环境验证过登录、关闭注册、PDF 解析、真实模型嵌入、Milvus 检索及引用；旧版回滚兼容仅覆盖已测试的读取路径。
- 嵌入适配器需要配置部署方的 HTTPS 上游地址；图服务使用的 APOC 过程须在切换方案中验证。环境配置、恢复点与运行身份的实际证据由部署方私下维护。

## 历史产品变更与验收记录

以下是对应日期的功能与验证证据，不代表当前设备的运行状态。

## 2026-09-28 产品发布记录（历史）

**运行版本与资产：**公开「Octo 小丘」的 WeKnora 后端已切到 [PR #96](https://github.com/90le/octo-weknora/pull/96)（发布源码提交 `d069583c88aad435100277ee454bfd11fccef51b`，合并提交 `a81d7007d4a228ec0cf0035bc17d6fc03f19a0ed`，两者 Git tree 相同）。生产 app Image ID 为 `sha256:39970c1468ef912a511410c79850344a8b02d1769f5068599798e14408d94ae7`；前端沿用 #93 的 `sha256:4c234155990763f3d1c22d41d82aa2ffac344f78c4208a8698cb642e3bfec1f4`。独立回读：迁移 `107|false`，4 个活动知识库、5 个 Octo 区域、7 条查询绑定、0 条维护授权、1495 条活动知识；app 与前端健康均为 200，Octo daemon 与 OpenClaw gateway 仍运行。私人小丘和其他 Bot 未切换。

**主线 2 本次交付：**[#95](https://github.com/90le/octo-weknora/pull/95) 把“多仓最新发布”从单个布尔证据改为按用户点名仓库分别核验，显式 owner 不能借同名仓证据；完整、唯一的授权目录可补救预检失败后的模型自主 `list → latest`。只对部分目标拥有本轮可信 GitHub Release 标记的纯多目标发布题，服务端才给出确定性的部分答复：已核验仓库只列截至核验时间的稳定版标签和官方链接，其他仓写未核验，不据此推断更新内容、发布日期或源码实现。[#96](https://github.com/90le/octo-weknora/pull/96) 修复了 `channel-octo` 仓库名把纯发布题误判成“接入能力”问题；真正询问支持或接入时，双重证据要求仍在。

**验证与实际回答：**两个 PR 的 Go 构建测试和 lint 均通过；Linux 使用生产 `anydoc` 构建标签运行了证据包、Agent、IM、Octo 适配包测试，证据包 race 测试和 Go vet 也通过。每次发布都从新的 PostgreSQL／文件恢复点启动内部隔离候选，登录和 4 库／5 区域／8 解析引擎／1495 条知识回读正常；候选已定点清理。真实「Steward 联调群」使用已获准的「Octo 小测」复测同一道**开发回归题**：#95 的答复只笼统指出缺项；#96 的答复明确给出 `octo-android` 截至核验时间的稳定版 `v1.3.7` 及[官方 Release](https://github.com/Mininglamp-OSS/octo-android/releases/tag/v1.3.7)，把 `codex-channel-octo` 标为未核验，未推断更新内容。两轮均正确引用原问题、各投递 1 次，未新增知识缺口，测试 CLI 凭据已退出。

**仍未解决：**“每仓都取得 Release 证据”仍不能自动证明模型的每句结论与正确仓库、版本和 Release 正文对齐；A/B 标签互换、更新摘要是否受来源支持、发布标签与源码快照提交对齐，仍需逐主张验证。历史 9 题已参与此前修复，属于开发回归而非未接触盲测；本轮没有用它们声称总体答题质量提升。主线 1 的真人群主写入验收按用户要求跳过，不记为通过。#96 是仅替换 app 的发布：直接回滚使用 #95 app 镜像 `sha256:4a200805ded9a4a24fb28f49612a1d39d2b791e3d4029eb52aa129bdf848a3ee`，前端未改，仍使用 #93 UI。

## 2026-09-28 PR #93 控制面发布后快照（历史）

**运行版本与范围：**公开「Octo 小丘」的 WeKnora 后端与管理前端已切到 [PR #93](https://github.com/90le/octo-weknora/pull/93)。发布源码提交为 `b44d56197948f7c83499d5ca53697e9b1e2133a4`，合并提交 `9900c64d79c3d258e4ac041f126ad5d7dc95eaa2` 与其 Git tree 完全相同。生产 app Image ID 为 `sha256:b2948cc05c93f61424e34a04e67e776bce6b5ee3e486e394258dabe48082e05b`，UI 为 `sha256:4c234155990763f3d1c22d41d82aa2ffac344f78c4208a8698cb642e3bfec1f4`；PostgreSQL migration 为 `107|false`，app `/health` 和前端 `/` 均返回 200。现有资产回读为 4 个活动知识库、5 个 Octo 区域、7 条查询绑定、0 条维护授权、1495 条活动知识，无孤儿绑定。私人小丘与其他 Bot 未切换。#91 的单轮 `65536` 总生成上限及工具参数截断保护仍随当前版本保留；它不是独立的“思考 token”开关，LLM 停滞超时仍为 300 秒。

**主线 1 已发布的范围：**候选恢复及受保护 API 已验收直接查询、继承查询、仅维护授权三种最终使用关系，并确认网页删除在任一 Octo 有效使用仍存在时返回 409。Chrome 真实管理界面已核对知识库反向用途；页面按同一投影展示直接／继承／仅维护及其区域来源。解绑预览会在确认前重读影响范围；变化时不执行。知识库删除与绑定变更在服务端以同一知识库行锁串行，避免并发绑定绕过删除依赖检查。

**真实 Octo 验收：**获准的「Octo 小测」以自己的原生 Bot UID 在「Steward 联调群」完成临时维护授权的只读核对：AIBP 产品知识库“可维护但不可查询”；撤权后重问变为“无可维护知识库”，同时仍能读取该群原有两库。跨区域查询中，AIBP 主群只列出 Octo 官方库和腾讯会议库，Bug 子区只列出 AIBP 产品库。小测在 Steward 群对空的 AIBP 产品库走了两次完整的“预览 OP 编号→同一身份确认”：绑定后服务端读回 1 条，解绑后读回 0 条。另一个仅供拒绝验收的 OP 在 AIBP 群确认被拒；撤销维护授权后回到原群确认仍被拒，均未产生绑定。第一次脚本把 `message_seq=0` 误作有效锚点，未计入验收；重跑后按原生 message ID 与引用关系核对的 11 条输入均在 `octo_message_inbox` 呈 `delivered`、每条 1 次投递。测试 OP 已取消，临时维护授权、渠道维护 Bot 白名单和测试 CLI profile 均已撤回。测试过程中未发布知识，也未修改现有文档。

**仍未完成与外部边界：**Octo 目前的 `group.members` 响应没有提供小测的 `bot_admin` 字段，页面原生角色诊断也明确提示“平台未提供可验证的 Bot 管理字段”；本次 Bot 维护验收采用已有的“允许提问 Bot＋显式维护 Bot 白名单＋本区知识库维护授权”兜底，不能称为原生 Bot 管理员自动识别。管理界面已经只读核验丘彬彬的原生 UID 在 Steward 联调群为群主；真人群主在 #93 发布后的写入／撤权复核按用户要求跳过，不能记为通过。为此开启的短时测试授权已按自动到期任务撤销，测试绑定和维护授权读回均为 0，临时任务文件已清理。跨仓复杂题、逐主张语义支持、65536 token 满额输出、无工具纯文本截断、长期成本和九题冻结夹具中尚未执行的项目仍由 Agent 质量主线继续验收。

内部候选的 app、UI、PG 容器、独立网络和精确候选目录，以及不再被容器挂载的源码／镜像构建暂存目录已定点清理，发布工作目录从约 1.8 GB 降至 684 MB，生产镜像、归档与备份保留。不要据全局“可回收”数值宽范围 prune。旧 `knowledge-source-sync.timer` 自 9 月 20 日起停用，其 one-shot service 的 systemd failed 状态已重置，历史日志仍保留；当前 60 条 GitHub 来源均是应用内增量同步，数据库记录的最近同步时间为 9 月 27 日晚至 28 日清晨，不能把旧 unit 的状态当成现行同步故障。现行发布不等于所有 Bot 流程和文件格式均已验证。

## 2026-09-28 PR #91 发布后快照（历史）

#91 公开小丘后端业务提交 `ce827a12647f5ba723511b900b72979a4bf68490`、合并提交 `5592f7ff20c721ba7638d626e2ad38e3530c5c27`；旧 app Image ID 为 `sha256:1d736e608c6a50fbf560453341d796a3149a203db0014535bac8177ea1b97327`，UI Image ID 为 `sha256:dd2bae75c16daf552ee5f3ff00ee4cf42be852c128ed3ca9b23ae15d92866eb1`。#91 拒绝执行模型长度截断造成的不完整工具参数，只给一次完整且小于 8 KiB 的恢复机会，并撤回被拒调用前流出的半截正文。Steward 联调群中，小测提出的普通 CLI 安装题和源码路由题各收到一次答复；后一题的短行 GitHub 链接曾与固定提交字节核对。没有在线上刻意触发满额截断；那条源码答复正文的一处手写目录标签多出 `client/`，可信链接路径正确。

## 2026-09-28 PR #89 发布后快照（历史）

**运行版本：**公开 Octo 小丘的 WeKnora 后端已切到 [PR #89](https://github.com/90le/octo-weknora/pull/89)，业务代码 `a87b85400c99ee7c5139df6c49318d47aa8e71ce`，合并提交 `bbae88c00d30bb6d75a4e6b12fe2215d90a5f7fb`。app Image ID `sha256:3336b5cf539e9bc8d4fcdf6831aa3283bec42b1057c272f5cb8db9463663e140`；UI 仍为 `sha256:dd2bae75c16daf552ee5f3ff00ee4cf42be852c128ed3ca9b23ae15d92866eb1`，容器内二进制 SHA-256 为 `a29f2a32ca116f4b10ed03aa34bc583a84029af2739c9dfbb741ca5bfd2cdba7`。独立回读：健康 200、迁移 `107|f`、4 个知识库、5 个 Octo 区域、1495 条活动知识、区域公网搜索开启数 0；OpenClaw Gateway 与 Octo daemon active。私人小丘、其他 Bot、前端、知识库绑定和模型配置均未切换。

**已交付的 Agent 质量改动：**[PR #85](https://github.com/90le/octo-weknora/pull/85) 提供独立多来源评测夹具；[#86](https://github.com/90le/octo-weknora/pull/86) 增加逐处来源链接、源码原始行号与单快照搜索分页；[#87](https://github.com/90le/octo-weknora/pull/87) 修复目录树分页并引导精确引用；[#88](https://github.com/90le/octo-weknora/pull/88) 从注册层限定只有真实返回的最多 12 行源码才有可引用句柄；[#89](https://github.com/90le/octo-weknora/pull/89) 把可信仓库身份和窄读资格带到 Octo 出站，遇到明确的“讲 A 仓却引 B 仓”时，最终回复改为不确定答复并标记 fallback、清空知识引用。多仓回合在归属核验前只展示工具状态，不乐观流出模型正文。它是确定性归属防线，**不能**证明同仓来源在语义上支持每句话；无明确归属的比较句和无引用断言仍需主张级评测。

首轮源码题曾被误判行号：网页抽取视图压缩了空行；已用相同提交 Git blob 原始字节更正，并保留原报告。#86 后 CLI 文档题质量通过，源码题仍有宽引用；#87 独立源码题事实正确但宽引用；#88 旧源码题出现 4 条短行链接，约 26.4 秒／143145 token，超 10 万成本阈值。#88 独立双仓题在 cc 段落误引 codex，约 70.5 秒／726328 token，**未通过**。#89 后新双仓 SDK 小题一次投递，两个仓库的固定提交短行链接均经 Git blob 核验，约 27.6 秒／183855 token；旧错误答复的私有回放也被归属检查识别。#89 后普通 CLI 文档题内容与相邻来源正确、一次投递，但约 117.5 秒／161139 token，时延和成本未达标：首轮模型 `finish=length`，用满 32768 completion token，工具参数被截断而未执行；下一轮重发检索才成功。九题尚有 6 项未跑，Wiki 项因无可用已发布页面跳过；上述样本不代表全场景通过。

候选与旧构建副本已定点清理，保留 #88 app 镜像作直接回退和共同运行底座。最后回读根盘约余 13 GB、2 TB 盘约用 59 GB，均为时点值。

**下一步：**以独立问题集设计有界的“主张→同仓同版本摘录”核验和最多一次修复，替代继续堆仓库名／Markdown 格式规则。#88 双仓样本的 726328 token 中 721034 是累计 prompt，13 轮 69 次源码工具调用，工具耗时合计不足 0.9 秒；应验证受权的批量字面查询、稳定缓存前缀和模型输出截断的受控恢复，不直接缩小 1M 上下文或删减必要证据。600／6000 来源容量、发布 tag→源码提交对齐、真实 AIBP 资料、生产新文档解析及公网问答仍未整体验收；更多边界见下方历史记录和[计划](OCTO-PLAN.md)。

## 2026-09-28 PR #83 发布后快照（历史）

**运行版本：**[PR #83](https://github.com/90le/octo-weknora/pull/83) 已合并并切到生产后端，业务代码提交为 [`642f8c26d38fcff6ac5ce397e4b542b1f246e45e`](https://github.com/90le/octo-weknora/commit/642f8c26d38fcff6ac5ce397e4b542b1f246e45e)，app Image ID `sha256:5b417ce6b9ea5329bea84bf4a591b1733a69ae788694a63653b86112ff05ac36`；UI 仍为 `sha256:dd2bae75c16daf552ee5f3ff00ee4cf42be852c128ed3ca9b23ae15d92866eb1`。运行中的 `/app/WeKnora` 与本轮编译产物 SHA-256 均为 `b80a8627c768734f7a2606601f1fbd01dd73dd785c0d711deec88a49f121e08d`。独立回读确认 app 健康 200、迁移 `107|f`、4 个知识库、5 个 Octo 区域、1495 条活动知识、公网搜索开启数 0，OpenClaw Gateway 与 Octo daemon active。私人小丘与其他 Bot 未切换。

**此次增量：**#83 修复 Agent 已标记的“证据不足／其他 fallback”答复在 IM 历史中仍被存成 `is_fallback=false` 的问题；流式和非流式消息都保留最终答复事件的 fallback 标记，正常答案保持 false。自动测试覆盖两条路径的消息持久化、正常与 fallback 四种组合；App、Octo 适配器及 lint CI 均通过。候选容器、网络及临时源码副本已定点清理，保留 #81 镜像作立即回退。最后一次磁盘回读为根盘约余 14 GB、2 TB 盘约用 56 GB，均为时点值。

**验收边界与下一步：**#81 的真实群 `QA-2E9B-03` 已验证源码答案与固定提交短行号链接；#83 仅改变历史元数据，尚未人为制造新的线上 fallback 来复测，以免新增测试缺口记录。#79 的已存测试消息不会自动回填。下一步仍是独立多来源问题集与逐主张语义支持验证；当前可确认的是来源行段确实本轮已读，不能据此推断所有答案都正确。既有发布、同步容量、真实 AIBP 资料及外网问答限制见下方 #81 快照与 [计划](OCTO-PLAN.md)。

## 2026-09-28 PR #81 发布后快照（历史）

**代码与运行边界：**[PR #79](https://github.com/90le/octo-weknora/pull/79)、[#80](https://github.com/90le/octo-weknora/pull/80)、[#81](https://github.com/90le/octo-weknora/pull/81) 均已合并，生产后端对应 [#81 合并提交 `2e9b53c53b0ba38417448ea598420b25c039020b`](https://github.com/90le/octo-weknora/commit/2e9b53c53b0ba38417448ea598420b25c039020b)，运行 Image ID `sha256:ae29e192684f9234768d0070c9352723b0f01e070e77e82af418ceb8d230ef91`。前端未变，仍为 `sha256:dd2bae75c16daf552ee5f3ff00ee4cf42be852c128ed3ca9b23ae15d92866eb1`。独立回读确认后端健康 200、迁移 `107|f`、4 个知识库、5 个 Octo 区域、1495 条活动知识、区域公网搜索开启数 0、待处理 Octo inbox 0；OpenClaw Gateway 与 Octo daemon 均 active。此次仅切换公开「Octo 小丘」使用的 WeKnora 后端，私人小丘和其他 Bot 未切换。

**本轮能力变化：**#79 让 `source_browse.read` 的完整 JSON 穿过检索包装和工具预算；超预算明确失败，返回的末行及固定提交 URL 只覆盖模型实际拿到的完整行。过长预检摘录不再作为已展示的证据；Octo 流式与非流式终稿清除未经本轮读取的 GitHub 行号链接。模型网关明确拒绝可选 thinking 字段且无字段重试成功后，同一个模型实例的后续 Agent 轮次不再重复发送该字段，不改持久模型配置。#80 把仓库过滤的全局搜索实际扫描过的受权仓库身份写入私有证据审计，后续读取同仓源码可通过接入证据门槛；模型仅填写过滤词、只列目录或另一归属的同名仓库仍不能冒充证据。#81 允许固定提交、同文件、落在本轮已读范围内的至多 12 行短链接；未读范围、其他仓库、可变分支与宽泛手写行段仍会被拦下。

**真实群验收及失败样本：**在「Steward 联调群」使用原生「Octo 小测」Bot 身份发问，核对了真实消息和持久 inbox。#79 的 `QA-2279-01` 虽实际搜索、读取源码，却因过滤搜索未登记仓库身份而在 17 步、约 52 秒、416660 token 后错误兜底；这促成 #80。#80 的 `QA-DB264-02` 已在约 13 秒内一次投递实质答案，但第 2／1700／38 行的短链接被标为“未核验”；这促成 #81。#81 的 `QA-2E9B-03` 在约 15 秒内一次投递，5 个 Agent 步骤、60445 token，明确回答 `ws` 包，并保留可点击的固定提交 [导入行 `src/socket.ts:2`](https://github.com/Mininglamp-OSS/openclaw-channel-octo/blob/d824ba53ccac358a87b590c1e52f190fdd01e64d/src/socket.ts#L2-L2) 和 [实例创建行 `src/socket.ts:423`](https://github.com/Mininglamp-OSS/openclaw-channel-octo/blob/d824ba53ccac358a87b590c1e52f190fdd01e64d/src/socket.ts#L423-L423)；两处代码已与官方仓库固定提交对照。上述三条已成为开发样本，不能再当作独立验收集，也不证明所有回答的逐主张语义支持。

#79 首个候选暴露分词词典编译路径错误，已按运行镜像的 `/go/pkg/mod` 路径重编译并在候选登录、读接口通过后才切换；#80／#81 候选也通过登录及系统、知识库、区域、解析引擎接口检查。隔离候选容器、内部网络、候选数据克隆与临时源码测试副本已定点清理；保留现行 #81、上一版 #80 回退镜像及运行底座。最后一次回读根盘约余 15 GB、2 TB 盘约使用 55 GB，均为时点值。

**尚未完成：**本轮确认的是“链接确实指向本轮已读行段”，不是“每条结论都被紧邻行段语义支持”。下一步建立独立问题集，分别验证源码、RAG 文档、Wiki、发布版本、跨仓复合提问、追问、错误和越权路径的事实与逐主张来源；再决定是否增加有界的主张核验／补读步骤。模型可选 thinking 字段的实例级回退只减少同次请求的重复 400，不代表所有模型接口兼容性已验收。GitHub 发布 tag→源码 commit 对齐、PR #60 默认关闭的共享 Git 物理缓存与安全回收、600／6000 来源选仓与同步容量、生产新文档解析、草稿／越权复测、真实 AIBP 资料接入仍待完成。受控公网工具虽已发布，所有区域仍关闭，真实群外网问答未验收。旧 `knowledge-source-sync.service` 自 2026-09-20 起处于 timeout/failed，是本次发布前的历史状态，应与当前应用内来源定时任务分开诊断。

## 2026-09-27 PR #77 发布后快照（历史）

**代码与运行边界：**主线及生产 app 已切到 [PR #77](https://github.com/90le/octo-weknora/pull/77) 的合并提交 [`4925c30a7764c3162738626abc19c035cc774552`](https://github.com/90le/octo-weknora/commit/4925c30a7764c3162738626abc19c035cc774552)，此前 [#73](https://github.com/90le/octo-weknora/pull/73) 至 [#76](https://github.com/90le/octo-weknora/pull/76) 也已合并。生产 app Image ID 为 `sha256:5480aa9ef941b3d415eb916cd4492abdbec543a7227cd380b57076082f5dc1ef`，UI 未改，仍为 `sha256:dd2bae75c16daf552ee5f3ff00ee4cf42be852c128ed3ca9b23ae15d92866eb1`。以上是运行状态与资产回读，不是问答质量验收。

**本轮完成的代码与发布：**#73 按实际模型上下文扩大点名仓库的受权检索和来源读取预算，并给源码目录增加仓库过滤／分页、给受控公网查询补严格的原问题边界；#74 修正“固定版本资料”被误认成最新发布查询；#75 使源码目录接受模型实际发出的 `query`／`repository_query` 与分页参数，发布目录支持分页；#76 在受权 Octo IM 会话的跨轮历史中保留用户提问和最终答复，不重放上一轮的工具轨迹，失败答复也不作为可信的后续语境；#77 修正不完整源码搜索场景下已读取 README／源码证据的判断，从已验证的 GitHub 配置提取规范仓库身份，并区分定向搜索与全局零命中。构建／CI、隔离候选与生产健康均不能替代真实问答验收。

**真实问答进展与质量边界：**`QA-95A-01` 的复合问题误走最新发布兜底，促成 #74；`QA-B2B-01` 的目录工具参数拒绝促成 #75；#75 上线后的 `QA-38D-01` 首轮模型请求及重试均返回 HTTP 400，无有效 Agent 步骤。#76 上线后「Steward 联调群」同题 `QA-A6DD-01` 未重现 400，但 21 步、约 112 秒后错误兜底为“缺少接入资料”。#77 上线后，同一真人身份在同一群的 `QA-4925-01` 一次投递成功，7 步、约 34.9 秒，答复区分了 Octo CLI 安装与渠道插件接入，没有重现 400 或错误兜底。**逐主张引用仍未通过验收：**所引 `src/channel.ts` 1700–1769 行不包含回答中的 WKSocket 内容（相关代码在[固定提交的 1614–1619 行](https://github.com/Mininglamp-OSS/openclaw-channel-octo/blob/d824ba53ccac358a87b590c1e52f190fdd01e64d/src/channel.ts#L1614-L1619)），所引插件 README 196–199 行与对应主张无关。此次结果说明答复内容与时延改善，不能据此宣称引用准确性、所有复合问答或 400 的全部场景已通过。

**模型与容量：**生产 Octo 小丘 Agent 当前配置为 `gpt-5.6-luna`、上下文 1,000,000、`max_completion_tokens=32768`、最多 30 次 Agent 迭代，历史轮数 12。上下文和工具预算可随任务使用，不能以固定的小额度截断必要证据；增加预算也不能替代受权选仓、证据核对及历史消息治理。60 条 GitHub 来源是文档／源码各 30 条数据源行，并非已验证的 60 个独立仓库或 600／6000 条容量证明。

**尚未完成：**优先实现逐主张到真实文档段落／代码行的验证，并用独立问题集复测引用、跨仓问答、追问与失败路径；评估受权来源的候选仓索引，避免规模扩大后逐仓线性扫描。排查模型 `thinking_control` 可选参数造成的重复 HTTP 400 与重试开销，但目前不能把单次未重现写成根治。版本 tag→源码 commit 对齐、PR #60 默认关闭的共享 Git 物理缓存、仓库级同步、缓存安全回收、600／6000 来源容量压测、完整生产新文档解析、草稿／越权复测、真实 AIBP 资料接入仍待完成。受控公网工具虽已发布，所有区域仍关闭，真实群外网问答及外发审计未验收。发布与恢复仍按 [部署契约](../ops/deploy.md) 进行，不能把健康检查、候选测试或单条成功答复当作全部验收。

## 2026-09-27 PR #71 发布后回读（历史快照）

本节保留 #71 时点的发布证据；其中“当前”“本轮”“现行”均指该历史时点，最新状态以上方为准。

**代码与生产边界：**主线与现行 app／UI 的业务源码为 [`a653db1bd7f290ef81ee5ebdae8a9525cfc65ee1`](https://github.com/90le/octo-weknora/commit/a653db1bd7f290ef81ee5ebdae8a9525cfc65ee1)，包含 [PR #71](https://github.com/90le/octo-weknora/pull/71)。运行 app Image ID `sha256:21c6f7724dac6aee78da2293e7f677723d59c727bebfb89520ec7c3df336c45d`，UI Image ID `sha256:dd2bae75c16daf552ee5f3ff00ee4cf42be852c128ed3ca9b23ae15d92866eb1`；先前 app/UI 镜像保留作回退。API／UI 健康均为 200，PostgreSQL migration `107` 非 dirty，5 个 Octo 区域的 `allow_public_web` 全为关闭。OpenClaw Gateway、Octo daemon 均 active；私人小丘和其他 Bot 未切换到 WeKnora。

**#71 发布证据与限制：**完整 Docker Hub 发布工作流在登录阶段失败，没有产出可拉取的全量镜像；根盘当时约余 18 GB。隔离库来自本次新的 PostgreSQL 导出及应用文件／来源快照：迁移 `106→107` 后，候选登录、4 个知识库、5 个区域和 Anydoc Available 均通过；旧 app 镜像在该隔离 `107` 库上也完成登录读取和原样保存区域规则。切换脚本最后的磁盘显示命令因文件末尾 CRLF 返回非零，但在其前已打印 `release=ok`；随后独立回读两张运行镜像、健康、迁移 `107|f`、4 个知识库、1495 条已完成知识、5 个关闭的公网开关及磁盘，确认切换成功，并已修正该私有脚本的行尾。生产资料新解析格式、草稿越权和公网检索尚未在本次发布后逐项验收；该备份不含 Milvus／Neo4j 卷，恢复前须核对各存储写入边界。

**真实 Octo 回归：**在「Steward 联调群」直接发送 `QA-A653-01` 的 Node.js 安装问题，未 @ Bot；小丘在真实客户端回复 `npm install -g @mininglamp-oss/octo-cli`、固定提交的 GitHub README 来源，原生引用并 @ 回提问者。对应 inbox 为 `delivered`、`attempts=1`。这验证该常规知识问答与投递路径，**不验证本轮公网搜索**；群／子区的公网开关仍全部关闭。

**本轮可观察结果：**只读源码目录现可按仓库名过滤和分页；知识缺口不再因列目录、读一份文件或不完整源码搜索而放行登记。复合发布／源码问题分别要求证据，未证明发布 tag 与源码快照为同一提交时保持未核实。Octo 处理中反馈通过原生 typing 实现：在「Steward 联调群」真实提问时，客户端曾显示 Octo 小丘的三点输入状态，最终答复后消失，不生成额外聊天消息。Linux App 全量检查、适配器专项与 lint 对应 PR 均通过；这些不是 600／6000 来源容量或所有业务问答的证明。

**真实群问答与质量边界：**「Octo 小测」在「Steward 联调群」的 `QA-0C8-02` 安装问题得到正确 npm 命令和可点击来源；`QA-README-04` 纠正了“基础 Octo IM 渠道必须安装 CLI”的错误推断；当前 `c1489d2e` 上的 `QA-SOURCE-05` 明确区分渠道插件和 CLI，投递一次成功。其 Agent trace 在同一回合成功读取插件 README 1–121 行与 CLI README 1–180 行，未发生工具额度拒绝，答复耗时约 14.7 秒。更早的 `QA-7AB8-01` 曾因 `Node.js` 中的 `.js` 被误判为源码问题而答错，已回退、修复并用相同问题复测；另一轮曾把插件仓库的 `.gitignore` 误作项目职责证据，现改为优先读 README。此验收只覆盖这些问题，**不证明所有引用都逐主张受到支持**；原生 WeKnora Evaluation 也仍只评 RAG 管线，不覆盖这套 Octo Agent。

**容量与恢复：**目标知识库活动知识 1447 条（均 `completed`），60 条 GitHub 来源 active（文档／源码各 30），逐来源最近日志均 `success`；当前同步、文档任务为 0。当前发布的私有阶段目录在 2 TB 盘，已制作 PostgreSQL 一致性导出、应用文件／来源快照和 Compose／环境恢复点，并把该 PostgreSQL 导出完整恢复到隔离库验证 migration `106`、4 个知识库及目标 1447 条知识；Milvus／Neo4j 不在此恢复点内，镜像回退与其数据恢复不是同一动作。保留现行 app 和上一版已验证镜像，不做宽范围 prune。

**仍未完成：**PR #60 的可选共享 Git 物理缓存虽在代码中，生产仍默认关闭；无目标源码全局搜索仍最多覆盖 64 条来源。当前 60 是数据源行（文档／源码各 30），不等于已验证 60 个独立仓库；600／6000 来源的受权选仓索引、仓库级同步、缓存回收和容量压测尚未完成。受控公网工具代码已发布但所有区域仍关闭，真实群外网问答、外发审计和多子问题公开检索仍待验收／设计。发布 tag→源码 commit 对齐、逐主张证据核对、真实产品 AIBP 资料接入、完整生产新文档解析及草稿／越权路径复测仍待进行，顺序见 [实施计划](OCTO-PLAN.md)。

## 2026-09-27 早些时候的来源恢复与发布证据（历史快照）

**资产与恢复基线：**切换时有 1269 条活动知识；本次恢复后，活动知识库「Octo官方项目知识库」（ID `40b39914-b200-4daa-ba3c-1dd666729ce7`）有 1447 条活动知识，全部 `completed`。60 条来源全部 active（30 条文档、30 条源码），每条来源的最新同步日志均为 `success`；旧六小时整点 Cron 数为 0，运行中的 GitHub 文档同步为 0。该库当前 `graph=false`，不能沿用下文 2026-09-16 的“图谱已启用”历史结论推断其当前配置。

**后续错峰周期的局部回读（06:04–06:06 CST）：**目标 KB 的 60 条来源最新日志均为 `success`，旧整点 Cron 为 0，活跃文档运行为 0，1447 条活动知识均 `completed`，app／UI 健康均为 200。其中 `octo-ios` 在 06:04 定时成功、`total=0`；`.github` 在 06:06 定时成功、`total=42`、`failed=0`。这些是本次时点和两条定时样本，不推断以后每轮结果。

**GitHub 文档来源恢复：**五条旧 `error` 来源都已通过正式同步，不能把此前只修复代码、尚未重跑的阶段误写成已恢复。

| 来源 | 本次同步与范围处理 | 最新结果 |
|---|---|---|
| Android | 11 个文档创建 | `success` |
| Chrome | 8 个文件跳过 | `success` |
| iOS | 首轮 59 个候选中 33 个 Xcode `.xcassets` PDF 失败；排除资源目录后再同步，跳过 26 个；首轮已创建 6 个、跳过 20 个保留 | `success` |
| Server | 84 个文档创建 | `success` |
| Web | 首轮 227 个候选中 `apps/web/e2e-kit/fixtures/html-attachment.html` 解析失败；排除该 fixtures 目录后预览 219 个，再同步跳过 219 个；首轮已创建 32 个、更新 2 个、跳过 192 个保留 | `success` |

另五条最新原为旧版 `partial` 的活动文档来源已在新版重跑，最新均为 `success`：speech 创建 6／跳过 4，cli 创建 27／跳过 6，adapters 创建 8／跳过 6，admin 创建 9／跳过 5，lib 创建 7／跳过 6。排除规则只作用于后续同步，初次成功导入的内容不会因为修改范围而自动下架；如需清理旧索引，应另行审阅精确归属与影响。上述成功状态证明这一时点的来源同步和知识完成状态，不单独证明真实群问答质量。

**真实群问答验收（单例）：**「Octo 小测」（UID `28896t9kvbl1fbd86fb_bot`）在「Steward 联调群」（`group_no=f242768884694ce89e86bdc236f525f7`）以消息 `seq 522`、ID `2103963709519859712` 询问 Octo Server 的构建准备及固定来源。「Octo 小丘」（UID `286wbc0bphb6af78382_bot`）以相邻消息 `seq 523`、ID `2103963761822830592` 回复相关 Go、`replace` 和构建步骤，并附[官方固定提交 BUILDING.md](https://github.com/Mininglamp-OSS/octo-server/blob/d72384470cb72188af4f99c2576f92d2a0e39738/BUILDING.md)；已核对该页直接支持回答。原生 reply 指向原提问，mention UID 精确指向测试 Bot。内部 channel `892c8469-c005-49a3-b783-abe796ffff9c` 的 inbox 复合消息 ID `octo:286wbc0bphb6af78382_bot:2103963709519859712` 为 `delivered`、`attempts=1`。此例只覆盖该构建问答与对应出站路径，版本、多仓及其他文档问答仍需分别验证。

验收后停止并移除 4 个隔离候选容器和候选网络，确认无挂载及打开文件后，定点清理候选克隆目录约 871 MiB、旧范围预览测试缓存约 4.0 GiB、`ff60725e` 发布暂存的源码／包／UI／npm 产物约 1.4 GiB。生产应用未重启。需要时可由备份重建隔离候选。下一次构建须继续把 `TMPDIR`、`GOTMPDIR` 和重型构建缓存指向数据盘，不执行宽范围 prune。

`/var/lib/containerd` 约 50 GB，BuildKit 私有缓存约 43 MB。当前 app 镜像约 2.18 GB 独占空间，保留的回退 app 约 1.81 GB；若以后只追加镜像、不清退旧版，根盘仍会下降。生产 app／UI 和 OpenClaw 服务未重启。短期按 [部署契约](../ops/deploy.md) 控制构建峰值、保留一版回退并核对物理余量；长期需为 containerd 准备 ext4／XFS `ftype=1` 的兼容存储，或经运维扩容根盘。现有 2 TB XFS `ftype=0` 不可直接作为其 overlay 镜像层目录。

**根盘增长归因与同硬件试探（2026-09-27 09:20 CST）：**用户报告开发期间根盘空闲约 60 GB → 30 GB → 21 GB；缺少每个历史时点的完整磁盘快照，不能逐 GB 归因。当前 `/var/lib/containerd` 约 53.1 GB（约 50 GiB），其中 9 月 22–23 日形成的镜像快照约 27.3 GiB，支持开发构建是主要增长来源；Docker 镜像与构建缓存有共享层，不能把两项逻辑用量相加。在不增加磁盘、不重格式化现有 2 TB XFS 的条件下，已在其上临时创建 512 MiB 预分配 ext4 文件镜像，于隔离的挂载命名空间验证 OverlayFS 的读取、覆盖写入、删除和重命名均通过；随后卸载、确认 loop 关联消失并删除测试目录，正式 Docker／containerd 未重启。这仅证明内核及文件系统组合可用，未验证生产迁移、容量峰值、开机挂载顺序和恢复。长期若采用此路线，仍须停用相关容器、备份并保留旧根目录、预分配足够镜像空间、保证挂载失败时 containerd 不启动，并完成重启及回退演练。

**待启用与未完成事项：**本次生产文档与源码仍按数据源各持一份物理 Git 传输缓存；PR #60 的可选共享镜像代码默认关闭，尚无生产启用与双用途共享获取验收。仓库级 HEAD 合并、明确的 GitHub API 速率预算、安全自动回收和 webhook 尚未实现。下一步按 [实施计划](OCTO-PLAN.md) 扩展真实群问答、审阅来源范围并监测后续周期健康。

## 历史发布：隐私修复（2026-09-23 15:58 CST）

**隐私修复已发布。**[PR #41](https://github.com/90le/octo-weknora/pull/41)、[#42](https://github.com/90le/octo-weknora/pull/42)、[#43](https://github.com/90le/octo-weknora/pull/43)、[#45](https://github.com/90le/octo-weknora/pull/45) 已合并；最后的 #45 修复 QA 错误路径与 GORM SQL 警告泄露。生产 app 的不可变 Image ID 已回读为 `sha256:64e8489264404dc9d507efa544edbf4db9753d502775ca17d275be2ab90601bd`，对应合并提交 `43030dd1c2cdb2b75c82d28380c0c3d109369eea`，构建源归档校验值前缀 `7723ce70`；UI 仍为 `sha256:1406a7f1…`。四项 PR 的 Go 测试／构建与 lint 检查通过，#45 的 scope 检查也通过。生产后端健康 200、未认证知识 API 401、前端 200；认证系统信息返回完整 `43030dd1` 与 migration `105`、4 个知识库、Anydoc 可用。PostgreSQL migration `105` 非 dirty，4 个活动知识库、60 条活动来源、4 条问题，运行中的同步／解析均为 0；IM 通道启用 1 条、inbox 处理中 0 条，Octo 小丘 WebSocket 运行时已初始化。私人 OpenClaw Gateway 与 Octo daemon 保持 active。

**真实群验收与隐私回读：**授权的「Octo 小测」在「Steward 联调群」原生 @ 一次，小丘以唯一相邻消息 `seq 520→521` 回答；inbox `delivered`、`attempts=1`，原生 reply 与 mention 精确指回提问者。答案给出 `npm install -g @mininglamp-oss/octo-cli` 和 `octo-cli --help`，附两个固定提交的 GitHub 官方 README 来源，两条链接 `HEAD 200`。生产日志对此次测试标记、答案安装命令原文均为 0 命中，HTTP body 字段为 0。验收只覆盖该 CLI 安装问答和对应日志路径，不能推断所有问题、模型 provider 或错误分支均无泄露。

**候选与回退边界：**前两轮 `e9b3f826`、`b0740b68` 隔离候选分别被合成隐私哨兵阻断，均未部署；它们各约 592 MB 的备份留作回退／证据。`b0740b68` 曾在错误 `agent_id` 经 QA handler 与 GORM Warn 输出原文，已由 #45 修复并在第三轮验证。隔离候选未连接模型／Milvus，**没有完成 PDF 全流程或真实知识检索回归**；生产也只做了上述一个 CLI 安装场景，三条错误状态的 GitHub 文档来源没有重跑。多源证据计划、选取范围预览、单仓库双用途与按文件恢复仍未实现，见 [实施计划](OCTO-PLAN.md)。

**OpenClaw 收口：**五个旧公共 Agent 已经通过原生 Gateway 删除并移至 Trash，备份保留；现仅私人 `xiaoqiu` Agent 运行。计划任务从 13 条收敛到 3 条，六个 Bot account 恢复为启用／运行且原私聊绑定等值，并显式核对路由；旧插件停用。12 个旧 AgentDir 仍有 38 个打开文件句柄及 12 个活跃 lease，且 `main` 使用 `authInheritance`，因此保留目录及所需凭据；**删除 Agent 注册不等于可删除仍有引用的 AgentDir**。本轮未改变公开 Octo 小丘的 WeKnora 接入边界。

运行容器挂载、知识库数据、私人 OpenClaw 运行目录和发布回退材料保留。本轮共移除 23 个 Git 工作树（含本轮临时工作树）和 6 个 Junction 空壳目录，未合并的分支仍保留；桌面只读回查只剩主仓库和独立的 `octo-weknora-answer-quality-20260922` 克隆。该独立克隆的删除被自动审批以 `blocked by policy` 拦截，因此保留，不借其他命令绕过。迁移前须核对文件系统、存储驱动兼容性与回退方案，不能直接删除其数据目录或强迁。

## 历史发布：4b（2026-09-23 13:29 后）

生产后端已从 `3d58f986` 切换到合并提交 `4b2e84f882c8ba0e74619ba49c4bca348c31d484`，运行容器的不可变 app Image ID 为 `sha256:861b0f3d…`；前端代码未变，继续使用已验证的 `3d58f986` UI Image ID `sha256:1406a7f1…`。本轮一次发布包含已合并的 [PR #35](https://github.com/90le/octo-weknora/pull/35)（文档 blob 断流诊断与有限重试）、[#37](https://github.com/90le/octo-weknora/pull/37)（Octo 回答的来源传递）和 [#38](https://github.com/90le/octo-weknora/pull/38)（OpenAI 兼容模型通道的常规日志脱敏与分段计时）。三项均已通过 Linux 定向测试和 GitHub Go CI／lint；上线后健康 200、前端 200、未认证知识 API 401，登录管理页仍可见 4 个知识库。PostgreSQL migration `105` 非 dirty，4 个活动知识库、60 条活动来源和 4 条问题保持不变，切换时运行中同步及解析均为 0；Octo 小丘通道已在新 app 初始化。

隔离候选与生产运行容器的 app Image ID 均为 `861b0f3d…`。候选使用独立恢复数据库与 internal 网络，IM、报表、来源计划均关闭；健康 200、未认证 401、认证系统信息返回完整提交 SHA 和 migration105，认证知识库列表为 4 个；解析引擎报告 Anydoc 可用。**本轮未在隔离候选重新完成 PDF 全流程入库**，因为恢复库现有 KB 的向量／关键词索引需要候选网络未连接的模型与 Milvus；上一版使用同一已核验解析运行资产完成过合成 PDF 解析。

**上线后来源验收（13:17–13:18 CST）：**本人在「Steward 联调群」询问 Node 环境安装 Octo CLI，Bot 唯一回复给出正确 npm 命令，并在 Octo 实际出站消息中附 3 条 GitHub 固定提交资料链接；逐条 HTTP 可达且内容支持安装断言，本人在客户端确认能够点击打开。原生 `reply` 和 @ 均指向本人消息，inbox `delivered`、`attempts=1`；Agent 的结构化知识引用数从旧轮 0 变为本轮 3。[#37](https://github.com/90le/octo-weknora/pull/37) 的这条群内来源展示路径通过。该轮耗时约 46.7 秒、总 75,116 token；首轮模型因原 Agent 显式 `max_completion_tokens=4096` 返回 `finish=length`，两个可能不完整的工具调用被安全拒绝，下一轮重试后完成。本人随后在管理页把**仅 Octo 小丘**的上限调至 `8192`，数据库已回读；新设置是否使首轮工具正常完成、总成本下降，待下一条真实问题观察，不推断已有改善。

**仍未完成：**三条 GitHub 文档来源仍为 `error`，[#35](https://github.com/90le/octo-weknora/pull/35) 的有限 blob 重试不是可续传仓库同步方案，本轮没有擅自修改整仓选取范围或批量重跑。常规 OpenAI 兼容模型请求日志已去掉正文，显式专用调试文件权限已收紧；但上线后只读审计发现 AgentQA／共用 Pipeline INFO 仍记录用户问题或检索内容，正另行修复，不能宣称全链路日志已脱敏。其他模型 provider 的错误文本路径也需单独审查。正式的多源证据计划、范围预览、单仓库双用途和按文件恢复仍在 [实施计划](OCTO-PLAN.md)，不得宣称已实现。

## 历史发布：3d（2026-09-23 12:03 后）

PR [#34](https://github.com/90le/octo-weknora/pull/34) 已合并为 `3d58f986`，生产 app/UI 已切换到该提交的镜像。运行容器实际镜像 ID 为 app `sha256:003e148a…`、UI `sha256:1406a7f1…`；隔离候选和生产 app 已核对为同一 app ID，候选系统信息返回完整提交 SHA。第一次切换遇到并行构建覆盖可变标签，已立即回退旧镜像，查明候选实际 ID 后改用唯一验证标签重新切换；不能把最初的标签或被覆盖的 `5327805…` 当作发布依据。

生产回读：健康接口 200、前端 200、未认证知识 API 401；已登录管理页列出原有 4 个知识库。PostgreSQL migration `105` 且非 dirty，4 个活动知识库、60 条活动来源、4 条问题保持不变；切换时运行中同步与解析均为 0。Octo 小丘渠道已在新 app 初始化，`Steward 联调群` 的 `GROUP.md v6` 仍在线。隔离候选经恢复数据库、禁用 IM／计划任务后完成管理员登录及 4 库读回；合成 PDF 由 Anydoc 解析并产生 1 个正确分块。专用合成库未配置摘要模型，故不宣称摘要流程通过。

**上线后真实群验收（12:00–12:03 CST）：**本人先问“Octo 和 Loop 的关系是什么？”，再问“详细一点”；Octo 原生消息顺序为用户 514→Bot 515、用户 516→Bot 517，各有唯一相邻且切题的回复，不再触发无关发布兜底。两条 inbox 均 `delivered`、`attempts=1`；Bot 出站的 `reply` 分别绑定正确的用户消息，`mention.uids` 均为真实提问者 UID。第一轮约 98 秒、总 39,569 token；第二轮约 31 秒、总 42,603 token。每轮仅调用一次 `knowledge_search`，各约 2 秒。第一轮首次模型请求约 78.5 秒，其中约 77.5 秒处于收到可处理响应流之前；首次请求实际 prompt 为 14,628 token，不能由此断言网关排队、网络或模型预填充哪个负责。第二条用户入站 `Quote` 为空，说明这次验证了同会话追问，**未验证用户原生引用上一条 Bot 消息的路径**。Agent 保存的文本含知识库引用标记，但 Octo 实际出站删掉了标记且无来源 URL，**群内来源展示未通过**；答复内容正确不等于引用质量和时延已验收。

未改动既有知识库权限、来源配置或私人 OpenClaw。旧 c3 镜像及快照保留，当前补丁无数据库迁移。

PR [#35](https://github.com/90le/octo-weknora/pull/35) 已合并为 `20c930b4`，只改进 GitHub 文档 blob 的断流诊断与有限重试，**尚未部署生产**。截图中的 `octo-android`、`octo-server`、`octo-web` 三条文档来源仍为 `error` 且无成功同步时间；同仓库的源码只读来源成功不代表文档已入库。只读诊断发现这三条文档来源均选整仓，Android 当前 987 个候选中有 976 张图片，Web 828 个候选中有 604 张 PNG；文档模式逐 blob REST 获取，长任务任一读取失败便整源失败且不能跨运行续接。当前树响应均未触及大小或截断限制；旧日志没有具体失败阶段，不能断言每次断流的精确文件。60 条来源均配置六小时整点触发，后续须处理错峰、范围预览、可恢复进度和双用途共享获取，详见 [实施计划](OCTO-PLAN.md)。

## 历史接手快照（2026-09-23 10:13 CST）

项目根目录是 `octo-weknora`，公开知识助理「Octo 小丘」由 WeKnora 原生 Octo 渠道接收；私人「小丘」仍属独立的 OpenClaw 运行时。目标是让群、子区在授权范围内使用 RAG 文档、只读源码和正式 Release 证据，完成有来源的回答、问题登记与知识运营；不恢复旧 Steward 中继。本次接手只更新文档，没有部署、同步来源、恢复文档或发送群消息。

| 核对项 | 本次只读证据 | 结论边界 |
|---|---|---|
| 代码与发布 | 接手前本地 `main` 干净，HEAD `62faca3`；线上 app/UI 均运行 `c3c1f0c` 镜像 | `62faca3` 是接手前的文档合并基线；本页后续改动是否发布应以 Git 提交和线上镜像回读为准 |
| 数据 | PostgreSQL migration `105`（非 dirty）；4 个未删除知识库、1158 条知识记录 | 1156 `completed`、1 `failed`、1 `finalizing`；`finalizing` 是本次时点状态，发布前必须重新核对 |
| 来源 | 60 条活动数据源：只读源码 30 条均 `active`，文档入库 27 条 `active`、3 条 `error` | 这 3 条尚无成功同步时间；错误记录早于 `c3c1f0c` 上线，未证明新版重试仍失败 |
| Octo 业务 | 5 条区域、7 条查询绑定、0 条独立维护授权；4 条问题（3 `open`、1 `resolved`） | 记录数量不证明每条绑定或权限都已完成新版真实群验收 |

**待复核与未完成：**

1. 在「Steward 联调群」用现有获授权身份验收一条 Android/Web 正式版本问题和一条 `codex-channel-octo`、`cc-channel-octo`、`hermes-channel-octo` 多仓问题；逐条核对来源链接、内容边界、耗时和工具调用。新版本上线后尚无这两条真实群验收证据。
2. 分别重试 `octo-android`、`octo-server`、`octo-web` 的 GitHub **文档入库**来源，先看单条失败原因及旧版本是否保留，不批量重跑 60 条。`What's New` 在本次检查时为 `finalizing`；确认其结局后再安排发布或恢复。
3. `DAP_EVENTS.md` 是 1 条失败的 GitHub 文档候选；恢复运行记录为 0。管理员先预览、核对可恢复范围，再决定是否显式执行。URL 类型资料不属于这条 GitHub 文档恢复入口。
4. `AIBP 产品知识库` 当前有 0 条知识记录，尚不能宣称已具备真实 AIBP 产品问答能力。真实资料的接入范围需按维护授权和来源生命周期单独完成。

已知界面限制：恢复任务启动后，当前弹窗会持续轮询该 run 并禁止普通关闭；浏览器刷新后尚无“按来源找回正在运行的 run”的页面入口。后端任务和记录仍持久化，管理员应从任务记录核对结果，不能因页面状态丢失重复启动。

代码交付见 [PR #30](https://github.com/90le/octo-weknora/pull/30)、[#31](https://github.com/90le/octo-weknora/pull/31)、[#32](https://github.com/90le/octo-weknora/pull/32)；其通过的 CI、隔离候选和容器检查属于相应版本的历史证据，不能替代待做的真实群验收。

### 2026-09-23 群问答故障与规则更新

「Steward 联调群」的一轮“Octo 和 Loop 的关系是什么？”在 WeKnora 内先成功检索并生成关系答复，最终却被固定的“缺少发布记录”答复覆盖。生产记录显示一条用户消息、一次 Octo 投递、两次成功检索、两次多余的证据重试；这轮共耗时约 23.7 秒、累计约 13.3 万 token。根因是原问题被判为普通问题但未留下分类标记；群 `GROUP.md` 被加入模型查询后，引擎对混合文本重新分类，将群规则里的“发布”误当成本轮提问意图。不是知识库零命中或消息发送重试。代码路径见 `internal/answerevidence/contract.go`、`internal/im/execution_scope.go`、`internal/application/service/session_agent_qa.go` 与 `internal/agent/engine.go`。

已通过 Octo 原生接口把该群 `GROUP.md` 从 v5 更新到 **v6**，只替换了触发误分类的“发布”措辞，并补充“可回答时先简明回答、要求详细时沿原话题展开”；写入后按全文和版本回读，原文备份留在本机私有目录。此规则更新立即生效，但不能替代程序修复。程序修复已在 Windows 契约测试和隔离 Linux 的四个相关 Go 包定向回归通过；本节所述时点**线上代码尚未切换**。其他群、子区及知识库配置未改。已知边界是仅问“这条呢？”并引用上一条发布信息时，仍需后续结构化追问解析。10:38 CST 的只读复查还确认运行中的来源同步和资料解析均为 0，先前 `finalizing` 的 URL 资料已转为 `completed`。

## 历史发布范围：c3（2026-09-22）

线上知识助理后端与前端已发布为 `c3c1f0c37090a1eaa55d56a50314cc48d88f9173`。本次合并交付了 [PR #30](https://github.com/90le/octo-weknora/pull/30)、[PR #31](https://github.com/90le/octo-weknora/pull/31) 和 [PR #32](https://github.com/90le/octo-weknora/pull/32)：管理员显式的重启恢复入口、按证据类型分流的回答链路，以及 GitHub 批量来源和源码快照的规模化与恢复边界。

部署当时回读一致：PostgreSQL migration **105**、知识库 **4**、活动数据源 **60**、运行中的同步 **0**、待解析知识 **0**。这组数字是 9 月 22 日的发布时快照；9 月 23 日的现值以上方接手快照为准。后端受保护 API 返回预期认证拒绝，前端容器返回 HTTP 200；发布当时 OpenClaw Gateway 的 WebSocket probe 与 Octo daemon 均在线。

### 回答证据链

- **最新版本、更新内容、发布日志**：只查询授权仓库的 GitHub 正式 Release。普通分支、tag、package 版本或 RAG 片段不能替代正式发布记录。
- **点名的源码仓库与实现机制**：每个仓库分别进行受权快照检索和固定提交文件读取；引用固定 GitHub commit 与行号。一个仓库的 README 不能推断另一个项目的能力。
- **产品说明、FAQ、业务资料**：由文档 RAG/Wiki 使用真实段落证据回答。
- **资料不足**：只有相应受权查找真正完成后才可以回答“无法确认”；检索超时、未同步来源或零命中不会自动登记为知识缺口。

已实现的服务端控制包括：三仓 channel 问题的并行预检；预检完整后有限的定向源码读取预算，防止同一问题重复几十次读取；官方 Release 来源由 Octo IM 自动附加，且遵守 Agent 的 citations 开关。它们不是单靠提示词约束。

### GitHub 来源与规模化

- 源码只读快照与文档 RAG 入库保持分离；源码模式不会进入解析、分块或向量化路径。
- 同一提交只做远端 ref 核对并复用完整快照；提交变化时复用未变 Git blob；个别本地对象丢失时重新读取该 blob，不把整个来源永久标为异常。
- 批量选择超过 20 个仓库时，页面按每 20 个顺序提交，汇总 created / existing / failed / skipped；失败后的其余批次明确显示“未提交”，不会自动重试。
- HTTPS、SSH、`github.com/owner/repo` 与 `.git` 旧格式被规范化为同一仓库身份，防止重复来源。
- 未同步或不可读的来源会让全局源码搜索标记为“不完整”，不能把零结果当成穷尽结论。

### 当前可用的恢复入口

“知识库 → 数据源”的 GitHub **文档入库**来源菜单中，管理员可打开“恢复中断文档”。该入口只在点击后预演本来源已存储的文件候选；展示可恢复、排除和阻止原因；需要显式确认才启动；运行中只轮询该 run，当前弹窗不允许普通关闭。它不访问 GitHub、不发起普通同步，也不会显示路径、密钥、确认 token 或原始存储错误。当前没有自动执行任何恢复。刷新页面后的状态找回限制见上方接手快照。

### 尚待真实群回归

代码、Linux CI、隔离候选和线上容器健康均已通过；最新发布后还没有从“Steward 联调群”的真实成员身份重新发送版本问题与三仓项目问题。因此不要把当前容器健康写成这两条群消息已经验收。后续仅需用既有联调身份发送两条最小问题，核对回复、链接和工具次数；不需要新建账号、重新配置 Token 或批量测试。

## 历史记录（2026-09-21 及之前，以下各节均非当前状态）

以下各节保留当时的部署、清理、测试和限制，供追溯使用。其中“当前”“下一工作包”均指原记录日期；项目现状和下一步只以上方接手快照与 [实施计划](OCTO-PLAN.md) 为准。

独立知识产品已部署：后端与前端当前均为 `6aa0fe5ea116`，对应 [PR #18](https://github.com/90le/octo-weknora/pull/18) 的合并代码树。PostgreSQL 迁移为 **104**，SQLite 对应 **25**。公开「Octo 小丘」只有 WeKnora 原生接收端；仅删除了旧接入中该 Bot 的账号、路由与凭据项，私人小丘及其他五个 Bot 的配置、凭据逐项不变，原服务仍运行。

本轮修复了 GitHub 批量源码接入的两个实际问题：首次带凭据同步会在 clone 目标目录尚不存在时创建认证辅助脚本，现已改为在受限父目录短暂创建并在命令结束后删除；重复批量提交会按规范化的 `owner/repository + 用途` 返回“已存在”。旧的 HTTPS、大小写和 `.git` 形式也会识别为同一仓库，旧记录缺少用途时按“文档入库”兼容。新请求仍必须明确选择用途。

正式切换前，隔离候选使用一条已有的加密 GitHub 凭据完成首次源码同步（214 个文件）、固定快照发布和第二次同版本跳过（214 个文件）；大小写与 `.git` 变体返回同一已有来源，文档入库没有被误判为源码重复。候选库关闭了所有外发渠道和周期任务，正式库未写入测试数据。正式切换后，原先 20 条 askpass 失败来源与 10 条“已创建但未同步”来源均原地首次同步成功；没有剩余 askpass 错误或内部快照路径泄露。一个独立的历史文档入库来源仍因 GitHub 403 保持 error，未擅自删除或改写它的凭据。

GitHub 批量接入、公开 ref 兼容和浅克隆源码缓存已通过 [PR #11](https://github.com/90le/octo-weknora/pull/11)、[PR #12](https://github.com/90le/octo-weknora/pull/12)、[PR #14](https://github.com/90le/octo-weknora/pull/14) 合并并完成正式切换。隔离候选已验证首次同步、重复同步跳过未变文件、固定提交按行读取、删除来源后清理生成缓存，且不修改正式资产；正式切换后既有资产数量和数据库迁移均回读一致。

历史 [PR #16](https://github.com/90le/octo-weknora/pull/16) 修复了批量 GitHub 接入的空排除规则错误，增加同提交快照复用，以及来源内容的预览／确认删除链路。其发布时的资产计数是历史快照，不应替代本页顶部的当前发布状态。

WeKnora 运行时不读取旧 Agent 的配置、问题数据库、技能或工作目录。原始知识资产保留；旧聊天和问题记录没有自动迁入。原有四个知识库、两个主群及三个子区的接入配置保留，Steward 联调群增加现有 CLI 知识库用于问答。

## 已交付与证据

| 工作包 | 已交付 | 本轮验证 |
|---|---|---|
| 原生接管 | Bot 身份、私聊名单、群／子区独立上下文、原生 @ 与完整引用 | 真实群问答及重启后再次问答通过；本人真实私聊收发与授权知识范围已核对，名单只保留本人 UID |
| 配置页面 | 独立“渠道接入”“问题反馈”页面，报告与周报统一入口，联系人跟随知识库 | 真实浏览器导航、问题处理保存、联系人保存、报告预览通过；1366px 完整显示问题列，768px 筛选换行、表格可横向滚动 |
| 绑定与权限 | 多对多查询绑定、独立维护授权、子区继承及问题汇总、数据库目录登记 | 群内改名、解绑保留管理权、重绑实际成功；主群未泄漏子区答案；陌生 Bot 抢确认不执行 |
| 知识维护 | 服务端预览／原样确认命令，管理员专用草稿定位、完整正文与状态读取 | 真实保存草稿；公开检索不可见；自然请求定位后发布，解析完成且可检索；其他人不能接管确认 |
| 问题与报告 | 缺口、Bug、建议、来源及责任人、状态历史、文本／文件报告、原生周期任务 | 未要求“登记”也成功登记明确知识缺口；Bug 补充事实后登记；HTML 原生附件实际下载并核对内容、字节数；定时报告实际发送 |
| 来源组合 | RAG、资料文件夹与只读源码组合；页面选择已授权目录；固定版本引用 | 新 Markdown 原生入库成功；子区读取 RAG 与源码；源码计算由 42 更新至 54，回答引用新快照；旧快照仍读到旧内容；临时来源故障未丢失已有版本 |
| 资料空间与目录授权 | 独立资料空间页、挂载发现、目录树授权、数据源安全选择、同步撤权重核 | Linux 目录／权限／撤权目标测试、前端 19 项检查、类型检查、生产构建与 GitHub CI 通过；默认目录清理后只保留“资料接入目录”及其一个工作区授权 |
| 稳定性与删除 | 持久消息去重、有限发送重试、权限撤销复核、通用删除重试、固定删除回执 | 重启后配置与问答保留；两临时库 Milvus 向量均为 0，PG／Wiki／资源绑定与任务残留核对；原生删除前后测试原稿三文件哈希完全相同 |

代码检查：对应发布提交的后端格式／vet／全量测试／构建、前端测试／类型检查／构建、Docker、适配器和隔离专项均通过。另跑了定向的草稿撤权、确认幂等、跨范围拒绝、上传凭据隔离、断线、报告恢复与目录权限回归。静态检查、隔离启动和真实 Octo 行为分别留证，没有把健康检查当作全部验收。

## 资料空间与安全目录授权（2026-09-21）

- 资料输入链路已调整为“只读挂载 → 资料空间 → 当前工作区授权目录 → 知识库数据源”。“发现已有挂载”只扫描容器内 `/source-roots` 的一级真实目录；它不会挂盘、创建目录、授予权限、创建数据源或同步文件。
- 平台管理员在“知识库 → 资料空间”中管理已有空间、健康状态和当前工作区授权目录；数据源管理员只从已授权目录树选择范围。空间统计是全工作区基础设施数据，目录用量只显示当前工作区，页面不接受任意宿主机路径。
- 服务端只为系统管理员开放空间发现和授权接口；工作区数据源管理员的目录浏览只返回本工作区启用授权下的相对路径。路径穿越、绝对路径、链接及目录替换均拒绝，使用中的授权目录不能删除。
- 同步在取数后、每 16 个文档或最多一秒、流式检查点和源码快照发布前复核来源、配置、暂停状态和当前目录授权。撤权后不会提交新的游标或快照；已经完成的单项入库不回滚，已入库 RAG 文档也不会因停用目录自动下架。
- 发布前保存了 Compose、私有配置、PostgreSQL 一致性导出和应用文件快照；候选健康、资产、数据库版本和挂载均回读。发布过程中检测到外部新增数据源，首轮脚本自动回退；随后改为保护已有资产、允许独立操作追加后成功切换。没有删除或回滚这些新增资料。
- 初始完整镜像构建先后遇到第三方 BrowserSkill 补丁源漂移和 PyPI 超时。最终候选从当前已验证运行层继承 Anydoc、操作系统依赖和 BrowserSkill；重新编译本提交的 WeKnora 二进制、配置、迁移和前端。BrowserSkill 二进制、扩展包和许可证哈希与旧线上镜像一致。构建脚本同时补充模块文件与许可证清单的 LF 规则，避免 Windows 归档把版本或校验文件名附加 CRLF。
- 已实测：后端／前端健康端点为 200，两个新 API 路由均返回认证拒绝而非 404，应用无启动 panic，所有五个既有 `/source-roots` 只读挂载仍存在。仍未把这一轮健康和接口检查写成“群内问答、资料解析、所有角色和所有屏幕尺寸均已重新验收”；这些既有能力没有在本次改动中重写。
- 随后按明确清理要求，移除了 Octo CLI 源码／文档和 OpenClaw Octo 插件源码／文档四个默认只读挂载：Compose、`DATASOURCE_LOCAL_ROOTS`、资料空间记录和三个对应授权已同步清除。没有本地文件夹数据源引用这些目录，服务器原始仓库和文档目录没有删除。运行容器现只保留 `/source-roots/inbox`，资料空间与授权目录也各只剩“资料接入目录”一项；重启后的健康检查通过。

## GitHub 批量接入与源码同步发布（2026-09-21）

- 组织／作者仓库发现与批量接入已作为原生数据源页面的一部分上线。发现不会创建来源或同步；一次最多明确创建 20 个仓库，每仓库仍是独立数据源，分别保有权限、日志、失败状态和只读快照。
- 源码模式改为每个数据源独立的受限浅克隆 Git 缓存。首次同步取得当前提交需要的目录对象，不拉取完整历史；后续同步复用已有对象和此前快照。此前的归档下载是历史实现，当前发布不再依赖它，也不使用会在代理链路中按需补取树对象的 partial clone。
- 隔离候选使用公开 `Mininglamp-OSS/octo-cli` 的 `README.md` 完成真实 Git 连接、首次同步、第二次未变跳过、固定提交读取与来源删除后的缓存清理。候选应用和前端健康均为 200，候选数据库来自正式库的一致性只读导出；通道和周期任务在候选库中关闭，正式库未写入测试数据。
- 正式替换只重建应用和前端；运行后两个入口均返回 200，`TMPDIR` 为持久数据卷内目录。回读保持 **4** 个知识库、**115** 条知识、**9** 个数据源、**5** 个范围与 **7** 条范围绑定不变，迁移仍为 **104**。OpenClaw Gateway、Octo daemon 和原有两个沙箱也均恢复在线。


## 来源生命周期与同版本复用发布（2026-09-21）

- 批量创建在未填写排除规则时不再写入 `exclude:null`；历史空值按默认排除目录兼容。超过 100 条排除规则会在批次开始前一次性拒绝，而不会把同一个配置错误重复显示在每个仓库上。
- 同一数据源解析到相同提交时，仍先检查远端 ref；确认未变后会验证本来源私有对象并整体复用快照，不再 clone、fetch、遍历 Git 树或重新读取 blob。对象缺失或损坏时自动走完整同步。不同知识库、不同数据源仍不共享缓存或源码对象。
- 删除入口改为先给出影响预览。默认“仅移除来源”，保留已入库知识；危险选项需要短时、签名、绑定操作者和候选集的确认令牌，只删除 `tenant + KB + datasource_id` 精确匹配的生成内容。确认令牌同样区分不同 API Key。
- 主文件与提取图片都通过资源绑定引用计数决定物理删除；仍被其他内容引用的资源保留。旧 raw 文件路径没有足够归属证据时，危险清理会拒绝执行，来源和知识都保持原样，等待单独审计。
- 候选 app／UI 均返回 200；批量创建、首次同步、同提交二次同步、删除预览和无内容来源的确认删除均通过。正式 app／UI 返回 200，OpenClaw Gateway 与 Octo daemon 保持 active，迁移仍为 104。

## 界面职责

- **知识库**：资料、数据源、只读源码、发布状态、使用范围与联系人。
- **渠道接入 → Bot 与私聊**：Bot／Agent、启停、实际连接状态、私聊授权与消息处理记录。
- **渠道接入 → Octo 群与子区**：真实父子结构；优先显示可查询的库和维护许可，连接 ID 和角色排查折叠。
- **问题反馈 → 问题列表**：来源、提问人、负责人、状态与处理历史；UID 留在详情。
- **问题反馈 → 报告与周报**：按真实条件预览和导出，周期发送单独配置。

设置页旧书签会跳到相应新页面。旧桌面控制台入口已改为当前后台指引，旧代码与文档作为历史资料保留。

## 本轮修复的真实阻塞

- 文件上传旧接口已经退役；改用官方预签名 GET → 对象存储 PUT → 原生附件消息，存储上传不携带 Bot Token。
- 宽泛业务工具导致模型遗漏关键参数；拆为专门的配置、联系人、问题、维护文档查询、预览、确认和报告工具，共用同一权限与执行服务。
- 预览提示“确认创建”与服务端确认协议不一致；现在返回可直接复制的原始确认／取消命令，错误提示不再误称权限丢失。
- 管理员无法通过公共 RAG 定位草稿；增加仅维护者可用的文档查询，普通 RAG 继续排除草稿。入口权限与执行时权限同时复核，延迟答复也检查维护权撤销。
- 查看 Bot 身份曾误用注册接口，官方接口会更新 IM Token；现在保存与当前凭据绑定的已核验身份，页面只读。实际连续读取、打开配置及重新核验后，连接时间戳保持不变。
- 区分临时断线与互踢／鉴权失败；展示实际运行状态，启用不再等同在线。报告中断标记结果不确定，不自动重复发送；重试耗尽立即可查。
- 补上非 Redis 原生任务队列的周报处理器注册，以及同步重试成功后清除当前日志旧错误。
- 删除最后一个库时普通答复权限已消失；仅允许与本次可信确认绑定的固定回执“删除请求已提交，后台清理中”，不放回模型正文或检索内容。

## 清理与交接边界

两个临时知识库、四条测试问题、临时周期计划、测试目录登记与子区接入已清理。临时维护白名单和建库开关已恢复；测试 Bot 只保留原查询许可。隔离环境七个容器、两个独占网络及约 819 MiB 数据副本、临时隧道和凭据已移除，验收记录保留。没有删除 Octo 群或既有子区。原生删除证明未损伤原稿后，才由运维删除本轮生成的三个测试输入文件。两条原生软删除数据源历史、消息处理与操作审计按原生规则保留。

固定测试资料中，44 条来源经内容与 Git 对象核对后补充了可信版本链接；12 条因缺少可核对原稿或内容不一致而保留现状，没有编造对应关系。完整物理文件归因缺少删除前的全部路径清单；本轮只对已知对象核对，不声称全盘历史残留均已清除。

本人已实际发送私聊消息；服务端核对真实 UID、direct 会话和已投递回复，查询可用资料时仅显示获授权的 CLI 知识库，无需再要求固定测试句式。未做大并发压测或完整辅助技术兼容审计；角色、私聊隔离和重启保护另有自动化验证。当前保留的是已有固定版本测试知识，真实 AIBP 产品资料仍需由维护者提供。

本轮不增加 OpenViking、Loop 中继、源码向量化、LSP、强制卡片或另一个管理平台。文件上传／外部同步沿用原生生命周期；需要审核的资料使用文字草稿或尚未对外绑定的准备库，不能把所有上传文件一概说成“待审核草稿”。

## 历史发布与运维记录

以下记录是历史证据；当前状态以上文及后续本轮验收记录为准。旧文中的待迁入、OpenClaw 编排等描述已被 2026-09-20 的独立接入方案取代。

## 知识图谱引擎已启用（2026-09-16）

- 按 WeKnora 官方 `KnowledgeGraph.md` 接入持久化 Neo4j 2025.10.1，服务名 `weknora-pilot-neo4j-1`，Bolt 仅在 Compose 内网提供；Browser HTTP 仅映射宿主机回环地址 `127.0.0.1:17474`，经持久 SSH 隧道访问。
- `NEO4J_ENABLE=true`、`NEO4J_URI=bolt://neo4j:7687` 已注入 WeKnora 后端；重启后容器启动成功，Neo4j 认证和 WeKnora 系统页均显示 `Neo4j`。Milvus 向量与 PostgreSQL 业务数据不受影响。
- 仅对有资料的 `Octo CLI 官方项目知识库` 开启实体／关系抽取作为小范围验证；未修改 IMA，也未对全部测试库批量重算。最小 README 重解析完成，在 Neo4j 中验证 12 个实体节点、7 条关系。
- 查看入口：本机持久隧道提供 `http://127.0.0.1:17474/`，HTTP 200 已验证。浏览器登录及端到端查询尚未单独验收，不能由页面可达推断 Bolt 查询可用；Tailscale Serve 尚未启用。
- 图谱是按知识库的可选增强管道，不是向量模型或图片数据库。后续打开其他 KB 仍需配置抽取示例、确认模型成本并重新解析对应资料；不开启的 KB 继续使用 Milvus／关键词检索。


## 腾讯会议知识库创建回滚（2026-09-17）

- 用户确认本轮只需要创建和配置知识库，不需要代为上传资料；已删除误创建的 `腾讯会议蒸馏记录`（`4d8ec93b-f564-492c-93ac-69aff1ebd458`）及其 12 个数据源。

- Milvus 目标向量已核对为 0；现有 AIBP、Octo CLI、OpenClaw Octo 插件三个知识库重启后检索仍返回 200。应用调度器恢复为 0 条定时任务。
- 本次没有为会议资料保留 Wiki／图谱配置；后续重新创建时采用单一 KB 配置，RAG＋关键词检索和多模态解析优先，Wiki／图谱按需要开启。


## 已删除知识库残留清理（2026-09-17）

- 按用户确认，定点清理 `IMA`（`ca73d305-89e6-4dbf-a8c3-ab0049021113`）和 `测试知识库wiki`（`eb2c206f-a011-4175-ab01-20c57634f676`）。未创建备份。
- 两个目标的知识库、文档、分块、Wiki 页面／文件夹／版本、资源目录、资源绑定、数据源、IM 渠道和 Octo KB 绑定均已删除；7 个残留物理文件已通过受限 root 辅助容器删除。
- 目标 Milvus 向量为 0，Neo4j 目标节点为 0；现有 CLI／插件／AIBP 知识库保持不变，Neo4j 仍保留 CLI 测试图谱的 12 个节点和 7 条关系。

- 这次是定点运维清理，尚未把同样的 Wiki／资源目录清理逻辑补回通用删除代码；后续删除流程仍应增加失败重试和完成校验。

以下版本号是各阶段历史发布证据，当前在线版本以上述统一发布为准。

## 首批 Octo 管理部署证据（历史基线）

- 后端：`d956fcaf5d43a7bff06b2e0375c824a47b6b3af2`；前端：`b705f549a9b5799baec2170e71949ce75b520f8c`。后续差异只有前端修复及可选构建脚本，没有混用不同后端协议。
- [PR #3](https://github.com/90le/octo-weknora/pull/3)、[PR #4](https://github.com/90le/octo-weknora/pull/4) 已合并。
- 最终 PR #4 CI：后端全量 vet/test/build、lint、隔离专项、前端全量测试/类型检查/构建和 Docker 镜像均通过。
- [后端 CI](https://github.com/90le/octo-weknora/actions/runs/34834162688)、[前端 CI](https://github.com/90le/octo-weknora/actions/runs/34834162735)、[隔离专项](https://github.com/90le/octo-weknora/actions/runs/34834162748)。
- 隔离副本启动和迁移、鉴权资料访问、正式切换后的健康与镜像回读已通过。三份既有接入资料的数量保持 0／35／21；这不是全平台知识库总数。
- Chrome 实测：官方名称刷新更新验证时间；真人群主识别正确；缺少 bot_admin 时不授管理权限；子区只展示对应绑定；KB 反查展示主群和对应子区。
- 修复并实测设置页面重复挂载；未知 Bot 管理身份不再显示为已确定的普通成员。
- 原生加密主密钥已在私有服务配置启用，Octo Token 加密入库、不回传浏览器。运行恢复材料和私有配置路径保留在私有运维交接，不进入公共仓库。

## GitHub 数据源交付（2026-09-15）

- 原生“知识库 → 设置 → 数据源”新增 GitHub，支持公开仓库免 Token、私有只读 Token、仓库／ref／文件或目录、原生调度与日志。保留目录，源码、隐藏文件、依赖、符号链接和子模块不作为文档入库。
- 增量按 blob 比较，固定 commit 来源进入原生检索引用。新文档处理完成后替换旧版；失败保留旧版，未完成候选不进入正式检索，重试复用候选。源端删除为可选；接口截断及选择范围改变不触发误删除。
- 真实验收发现原生异步解析会覆写稍后补写的来源与身份字段，已修复为创建时保存来源、处理结束后接管。首次失败没有算作通过；修复后原生全量检查恢复了同一候选，随后真实增量替换成功，只保留新版。
- 使用独立临时 KB 从本仓库同步进度文档，再通过正常合并更新主分支。观测到旧版在新版 finalizing 时仍存在，完成后旧版移除、来源固定到新提交。原生快速问答引用该新文档，正确答出 864 条／2560 维，来源不是旧资料。
- 文档详情增加原始仓库网址；预览／分块中的相对文档链接解析到相同固定提交，已在 Chrome 核对。不是任意目录或图片资源镜像；相对图片等更多资料类型仍需后续专项处理。
- [PR #5](https://github.com/90le/octo-weknora/pull/5)、[PR #7](https://github.com/90le/octo-weknora/pull/7) 已合并。当前后端 `4a4b89d779d6c87272316125e66ff06dd39b5361`，前端 `92535b791af024d1f267d469f04b01eaed9ecb0b`；两者差异仅前端链接修复，后端协议相同，无数据库迁移。
- 最新 [后端 CI](https://github.com/90le/octo-weknora/actions/runs/34925290877)、[前端 CI](https://github.com/90le/octo-weknora/actions/runs/34925290781)、[检索可见性专项](https://github.com/90le/octo-weknora/actions/runs/34925290810)、lint 均通过。隔离启动、受限 API 访问和正式镜像回读通过；未扩大原有 API Key 的范围，验收库由原生管理员页面创建。
- `--cache-parser` 已用于完整后端镜像构建并通过；下一次构建真实命中原生解析器缓存。发布辅助脚本的构建结果文件启动竞态已修复，没有跳过隔离检查。

本地代码工作树清理被自动审批策略拦截，未执行删除；主仓库提交已完成，工作树暂时保留。

临时验收 KB、数据源、资料和对话已通过原生操作清理并回读：原有 4 个 KB、5 个区域和 6 条绑定保持原状。最终检索保护上线后再次问答通过，未发送 Octo 群消息。

配置方法和限制见 [GitHub 数据源说明](../../internal/datasource/connector/github/README.md)。本次安全替换只作用于新增 GitHub 文档路径，没有静默重写其他连接器。首版限制 2000 文档、单文件 16 MiB／单批 64 MiB；超限或树截断明确失败。不是整库原子切换，也没有源码搜索工具。

## 服务器文件夹与源码交付（2026-09-15）

- [PR #8](https://github.com/90le/octo-weknora/pull/8) 已合并。原生数据源新增服务器文件夹，GitHub 增加源码与文本只读用途；全部文本语言后缀可读，已验证 JS／PHP／Python／未知扩展名。目录、文本搜索、按行读取、平台链接及固定仓库行号引用共用来源服务。
- 当时的公开源码实现通过 Git ref 广告和固定归档下载，不受匿名 REST 配额耗尽阻断；私有连接仍使用配置的只读令牌。该归档路径已由 2026-09-21 发布的浅克隆缓存替代；失败仍不发布部分快照。
- 原生 `source_browse` 工具已注册，接入 KB 授权、原生模型 ID 映射与引用协议。文件／标签选择不扩张为完整源码范围。Agent 前端增加工具选项，纯源码工具不强制配置重排模型。
- 实机：本地 5 个文本文件可读，密钥文件与越界符号链接被跳过；GitHub Octo CLI 整仓得到 207 个可读文件。两种只读来源存在时 RAG 文档数仍为 0。独立文档来源随后仅导入 README，原生解析完成。
- 临时只读 Agent 仅配置一个测试 KB 和 `source_browse`，实际读取 JS 函数后回答 calculateFee(100)=7，并生成文件／快照／行号引用。引用参数重复转义已修复，点击后打开正确代码。源码浏览页的 GitHub 链接固定提交并带行号。
- 本地源文件变更后手动同步产生新快照，日志为 1 个更新、4 个未变。旧引用仍对应原有快照。
- 后端镜像提交 `f175753a59d7c0420f3cb81cfd174f4a0a6e89e4`，前端 `74b889bd26e1d7cb53efb753a98ac9cd95b710bd`；差异仅前端，协议一致，无 DB 迁移。原 Milvus、模型配置、旧 KB／区域绑定保留。
- 最新 [后端 CI](https://github.com/90le/octo-weknora/actions/runs/34934031461)、[前端 CI](https://github.com/90le/octo-weknora/actions/runs/34934031362)、[隔离检查](https://github.com/90le/octo-weknora/actions/runs/34934031460)、[可见性检查](https://github.com/90le/octo-weknora/actions/runs/34934031418)、lint 均通过。过程中一个未修改的 SQLite MCP 并发测试曾出现 table locked，保留记录；后续全量检查通过，未屏蔽测试。

临时 KB、3 个数据源、文档、只读 Agent 和会话已清理；生成快照缓存已由原生删除流程清理，源目录中的本轮样例文件另行定点删除。原 4 个 KB、5 个区域、6 条绑定保留。

操作与接口见 [来源配置指南](../product/datasources.md)。本地 Git 远端引用有内容与可访问性核验，普通目录及未提交代码不冒充远端提交。

## 当前限制与下一工作包

来源基础能力和原生 Octo IM 身份／授权／会话隔离已部署，当前线上 OpenClaw 问答与私人小丘保持运行。下一工作包只在真实需求出现后推进：GitHub webhook、服务器目录变更监听、GitLab 源码快照、历史快照自动保留与配额回收，以及 LSP／符号索引。已软删除的历史来源内容也必须先出具精确预览和审计范围，不能由新删除入口自动批量扫除。它们均未实现，也不由本次健康检查推断为已验收。

复杂二进制资料解析、所有角色的真实群问答回归和所有屏幕尺寸仍分别记录和验收；管理页面预览不等于公共群问答已切换。

## Milvus 直接迁移已完成（2026-09-15）

用户确认全部现有 KB 为测试集，授权直接切换。复用已部署原生驱动，未修改后端二进制、未开发通用迁移平台。

- 在现有 Compose 中新增持久化 Milvus 2.6.11 单机服务；不发布宿主机端口，内部网络访问。独立于旧评估实例，数据目录位于现有数据盘。
- 四个现有 KB 与新库统一使用原生默认 Milvus（vector_store_id 为空，由 RETRIEVE_DRIVER=milvus 解析）。PostgreSQL 继续承载业务数据，旧向量和切换前数据库备份保留。
- 迁移 864 条、2560 维向量及文本／启用状态等元数据：CLI 518、Octo 插件 346，其他两库为空。没有重新调用向量模型生成这批向量；距离度量使用 COSINE，保留 BM25 文本检索。
- 两个有资料 KB 的实际 API 向量检索、关键词检索均通过；自然语言混合检索通过。Milvus 容器强制重建后仍为 864 条，API 再验通过。
- 5 条区域、6 条群／子区绑定逐行回读保持一致，KB ID 未变。OpenClaw Gateway 与 Loop daemon 保持 active；本次未要求真人重发消息。
- 修复部署中的评估服务 DNS 别名冲突、代理直连遗漏及 gRPC 解析后 IP 许可问题：长期实例使用唯一地址与固定内部 IP，定向允许连接，不放开整个内网。

本次不等于完整跨工作区权限回归、新文档解析或 Octo 对话端到端重验；这些边界按项目验收计划继续推进。旧评估实例未删除。恢复时不能忽略切换后新增资料；先暂停写入、备份当前状态，再按私有运维交接处理。

### Milvus 重复入口修正（2026-09-15）

此前一次性迁移同时登记了 DB VectorStore 和环境默认连接，形成两个相同入口，是部署配置错误。已备份后将四库统一恢复原生默认路由，软删除重复登记和零引用的旧评估登记；不删除向量、文档或群绑定。两库向量／关键词 API 再验通过，Chrome 设置页实测只显示一个 Milvus DEFAULT。旧评估容器仍未删除；设置页登记已清理。

### 问答模型 provider 改为 openai（2026-10-28）

知识问答模型 gpt-5.6-luna（`06500521-08a3-47a1-8b48-7e8185559e68`，租户 10000）的 `parameters.provider` 由 `generic` 改为 `openai`，其余字段（base_url、extra_config、context_window、视觉／嵌入参数、加密 API Key）逐字段回读未变，Key 的 md5 前后一致。改动用单字段 SQL 事务完成，未重启容器；模型配置在每次请求时从 DB 读取，日志随即显示 `provider=openai`。

原因是 provider 选择而非检索或网络：`generic` 走 chat_template_kwargs 思维控制，也不剥离采样参数。网关先对 chat_template_kwargs 返回 400，重试成功并返回工具调用；工具执行后的第二轮改走 OpenAI SDK 路径，SDK 因 `gpt-5` 前缀拒绝 `temperature=0.7`，在毫秒级本地报错（日志只写 `provider transport failed`，没有 HTTP 状态），答案合成同样失败，前端显示「抱歉，回答生成失败，请稍后重试。」。`openai` 映射到推理型适配器，剥离 temperature／top_p／penalty，并把 `max_tokens` 迁到 `max_completion_tokens`。

实测会话 `27e388ac-9f0b-4e98-bce2-1bf95920a768`：以真实 `agent-chat` SSE 提问「AdEff 竖屏模型的定价怎么算」，返回完整报价答案，`total_steps=2`，prompt 37474／completion 675 tokens，用时约 12 秒；日志两轮均为 `provider=openai`，第二轮（工具结果回填后）`status=200`，不再出现 `provider transport failed`。

边界：首轮请求仍会因 extra_config 里的 chat_template_kwargs 收到一次 400 并自动重试（约 1 秒开销），不影响结果；要去掉这次往返需另行调整 extra_config 或该 agent 的 thinking 开关。本次只改 provider，未改 agent 温度、thinking、知识库或其他模型。
