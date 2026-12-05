# 上线流程

本文是每次上线的操作顺序：**备份 → 迁移 → 切换 → 回查 → 记录**。它只写步骤和每一步的校验点。设备访问方式、Compose 配置路径和容器名在未入库的私有运维资料里，对照表见 [运维手册](runbook.md)。

发布约束（镜像从哪个提交构建、哪些数据必须落在持久卷、什么时候不允许切换）在 [构建与部署](deploy.md)。回滚在 [回滚流程](rollback.md)。

## 上线前

1. **确认代码版本。** 本次内容已合入 `main`，记下合并提交；该提交的 CI 结果已经逐项看过。
2. **列出本次的数据库迁移。** 在仓库根目录比较上一版与本次的迁移目录：

   ```bash
   git diff --name-only <上一版提交>..<本次提交> -- migrations/versioned migrations/sqlite
   ```

   没有输出就是无迁移。有迁移时，先按 [回滚流程](rollback.md) 判断它是“纯新增”还是“结构性”，这决定回滚方式。
3. **构建候选镜像。** app 与 ui 来自同一个提交，记下 tag 和完整镜像 ID。比较上一版与本次提交的 `docreader` 目录和 `docker/Dockerfile.docreader`（命令同上一步，路径换掉）：有差异就从同一提交再构建解析器镜像，否则解析器的改动不会生效；没有差异就不动它。构建方法见 [构建与部署](deploy.md#解析器镜像)。有迁移或依赖变化时按部署契约做完整构建，不用运行时镜像叠加。
4. **隔离验证候选。** 在隔离环境启动候选 app（独立的 PostgreSQL 和 Redis，不连生产），确认 `/health` 返回 200、注册接口返回 403、未带凭据的接口返回 401。有迁移时，先在恢复出的隔离库上演练一遍。替换解析器时，在同一台机器上用不带网络的临时容器分别启动线上镜像和候选镜像，把同一批有代表性的文档各解析一遍，比较文字、图片和耗时的统计值（不输出文档内容，验证完删除副本）。解析器每次运行都会给文档里的图片重新随机起名，比较文字前先把这部分名字去掉，否则同一个镜像的两次结果也不会相同。
5. **排空。** 切换前生产库里不能有做了一半的工作。在生产库上执行下面四条查询：

   ```sql
   SELECT state, count(*) FROM octo_message_inbox
   WHERE state IN ('queued', 'processing', 'reply_pending') GROUP BY state;
   SELECT count(*) FROM sync_logs WHERE status = 'running';
   SELECT count(*) FROM github_document_sync_runs WHERE status = 'running';
   SELECT parse_status, count(*) FROM knowledges
   WHERE parse_status IN ('pending', 'processing', 'finalizing') GROUP BY parse_status;
   ```

   第一条是已接收、但还没处理完或还没送达的消息，第四条是排队或处理中的文档，这两条不返回行才继续；中间两条是运行中的数据源同步，计数必须是 0。表名和状态值来自代码，`scripts/check_docs.py` 会核对本节与代码是否一致。

   有数据源定时同步的环境很少长时间空闲。做完备份、动手切换之前，把这四条再查一遍，仍然为空才切换。
6. **确认回滚方案可用。** 上一版的 app 和 ui 镜像仍在部署机上；本次要替换解析器时，上一版的 docreader 镜像也要在。

校验点：六项都成立才继续。任何一项未知，先查清再上线。

## 备份

1. 保存当前 Compose 配置，命名为 `compose.before-<提交>.json`，权限设为 `0600`。
2. 导出 PostgreSQL 全量数据，命名为 `pg-before-<提交>.sql.gz`。校验压缩包完整并记录 SHA-256：

   ```bash
   gzip -t pg-before-<提交>.sql.gz && sha256sum pg-before-<提交>.sql.gz
   ```

3. 记录当前运行的 app 和 ui 镜像 tag 与镜像 ID，这是回滚基线。本次要替换解析器时，docreader 的镜像 tag 与镜像 ID 一并记录。
4. 本次如果改动向量库（Milvus / etcd）、图库（Neo4j）或文件存储，再做一个覆盖这些存储的同一时点快照。只有 PostgreSQL 导出加应用文件，不算完整恢复点。

校验点：备份文件可读、哈希已记录、旧镜像仍在。

## 迁移

生产设置 `AUTO_MIGRATE=false`，迁移由独立的 `migrate` 命令行工具执行。应用启动时的迁移守卫在这条路径上不生效，不能指望它兜底。

- 有新迁移：在一个事务里执行本次的 up 脚本，然后读回 `schema_migrations`。
- 无新迁移：只读回版本，确认与上一版一致。

读回结果的记法是 `<版本>|<dirty>`，例如 `141|f` 表示版本 141、没有未完成的迁移。

校验点：版本等于预期值，`dirty` 为 false；新建的表或索引抽查存在。

## 切换

1. 只替换本次受影响的容器：通常只有 app；有前端改动时加上 frontend，有解析器改动时加上 docreader。
2. 更新 Compose 配置里的镜像引用并重建这些容器。不要执行 `docker compose down -v`。
3. **重载入口。** 用户入口是一个独立的 Nginx 入口容器，不是 Compose 的 frontend 容器。重建 app 或 frontend 之后要重载入口容器和 frontend 的 Nginx，否则入口会继续指向旧的后端地址，页面出现 502。
4. 核对运行中的二进制确实来自候选镜像：提交 ID 或 SHA-256 与构建时记录的一致。

校验点：容器状态正常，启动日志没有 panic 或 fatal。

## 回查

### 每次上线必查

| # | 检查 | 预期 |
|---|---|---|
| 1 | `GET /health` | 200 |
| 2 | 首页 `/` 及页面引用的 JS 文件 | 200，确认入口已刷新到新前端 |
| 3 | `/api/v1/auth/register` | 403，注册保持关闭 |
| 4 | 未登录访问业务接口，如 `/api/v1/knowledge-bases` | 401 |
| 5 | app 容器的环境变量 | `DISABLE_REGISTRATION=true`、`AUTO_MIGRATE=false`、`OCTO_PRESERVE_DELETING_KNOWLEDGE=true` |
| 6 | `schema_migrations` | 版本符合预期，`dirty` 为 false |
| 7 | 知识库与文档数量 | 与切换前一致 |
| 8 | 应用日志 | 没有 panic 或 fatal |
| 9 | 已启用的 IM 渠道 | 在线；运行事件里没有异常断连 |

### 按本次改动选查

| 改动涉及 | 至少验证 |
|---|---|
| 知识库或检索 | 登录后能列出知识库；原有文档、模型配置和绑定还在；用一个授权账号提问，回复带有预期知识库的证据；未发布的草稿不出现在检索结果里；范围之外的查询被拒绝 |
| 文档解析 | 用一种有代表性的文档格式走一遍配置的解析引擎 |
| 前端界面 | 实际打开浏览器走一遍改动的界面，包括直接输入地址、站内跳转和刷新 |
| IM 渠道或群／子区控制面 | 隔离库上的接口验收覆盖直接查询、继承查询、仅维护授权，以及知识库仍被使用时删除返回 409 |
| 数据库迁移 | 新旧读写路径各走一遍；确认旧镜像能否在升级后的库上启动 |

向真实群发送消息必须单独获得授权，不能为了验证而发。

HTTP 200、自动化测试通过或隔离环境通过，都不等于完整验收。本次没有做到的真实环境验证，登记到 [验收台账](acceptance.md)。

## 记录

回查通过后在 [发布记录](releases.md) 追加一条：

```markdown
## <日期>

- PR / commit：
- 镜像：app `<tag>`（<镜像 ID>），ui `<tag>`，docreader `<tag>`（替换了解析器时）
- 迁移：无 ／ <版本>|f（本次执行：<迁移文件>）
- 验收：必查项结果；选查项做了哪些、没做哪些
- 遗留：未完成的验证及负责人
```

回滚同样要记录：时间、触发原因、回到的镜像和迁移版本。

## 校验点不通过时

停止后续步骤，按 [回滚流程](rollback.md) 处理，回滚后再排查原因。
