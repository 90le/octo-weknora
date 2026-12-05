# 运维手册（生产环境事实）

> 整理自 [docs/history/OCTO-STATUS.md](../history/OCTO-STATUS.md)（截至 2026-12-04 的生产记录）与 [docs/ops/deploy.md](deploy.md)。
> 生产状态会变化：执行任何操作前，以服务器当前状态为准重新核验；本文件不替代操作前的核验。

## 环境与入口

| 项 | 值 |
|---|---|
| 生产主机 | `desktop-l9fnllu`（Windows，部署执行机 Deploy-Engine） |
| 访问入口 | 主机 `:18080`（Windows 端口转发到 compose 前端） |
| 运行形态 | Docker Compose：`octo-weknora-app` + `octo-weknora-ui` 双镜像 |
| 镜像命名 | `local/octo-weknora-app:<分支>-<提交>-anydoc`；`local/octo-weknora-ui:<分支>-<提交>` |
| Embedding 适配器 | `deploy/octo/`，监听 `:8090`，上游由 `OCTO_EMBEDDING_UPSTREAM` 指定（见 deploy/octo/README.md） |
| 文档站 | `/srv/www/weknora/releases/<id>`（website-docs 独立发布） |

## 数据库与迁移

- 生产 PostgreSQL：版本化迁移（`migrations/versioned/`）。截至 2026-12-04，生产最新已应用版本 **141**。
- 生产环境变量：`AUTO_MIGRATE=false`、`DISABLE_REGISTRATION=true`、`OCTO_PRESERVE_DELETING_KNOWLEDGE=true`。
- 迁移由独立 `migrate` CLI 执行；应用启动时的迁移守卫会被独立 CLI / `AUTO_MIGRATE=false` 绕过，不要依赖它兜底（详见 [deploy.md](deploy.md)）。
- SQLite（桌面 / 测试形态）：版本常量在 `internal/database/migration_sqlite_versioned_schema_test.go`（当前 59）。

## 备份与归档位置

- 切流前备份：`compose.before-<id>.json` + `pg-before-<id>.sql.gz`（单份 197–299 MB）。
- 归档根目录：`/srv/octo-ops-final-staging/`、`/srv/octo-isolated-20261027/`、`/srv/octo-tech-blue-03cfa76b3/`、`/srv/octo-yewen-7140075b2/`。
- 向量库恢复快照：`recovery/milvus-20261120T082254Z/etcd.db`（Milvus + etcd；容器重启策略 `unless-stopped`）。

## 每次操作后的回查清单

1. `GET /health` → 200
2. `/api/v1/auth/register` → 403（注册已关闭）
3. 匿名访问业务 API → 401
4. 前端构建产物（JS chunk）→ 200
5. 渠道状态：秒针业问、企业微信渠道在线
6. 日志无 panic / fatal

## 数据规模参考

- 截至 2026-12-02：知识库 10 个、文档约 590 篇。

## 本地私有资料

- 本机仓库根目录的 `本地运维资料/`（不入库，含设备拓扑与敏感信息）是私有运维补充，与本文互为参照；不得推送到远程仓库，换机或备份时按敏感性单独处理。
