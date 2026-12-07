# 运维手册（生产环境事实）

本文记录生产环境的现状，上线和排障时用它核对。操作顺序在 [上线流程](release-procedure.md)，回滚在 [回滚流程](rollback.md)，定期检查在 [日常维护](maintenance.md)。

生产状态会变化：执行任何操作前，以服务器当前状态为准重新核验。本文的事实截至 2026-12-06，来自已跟踪的发布记录；“运行形态”一行的服务组成另按当天运行中的 Compose 配置核对。

## 环境与入口

| 项 | 值 |
|---|---|
| 生产主机 | `desktop-l9fnllu`（Windows）。容器引擎是它上面 WSL 发行版 `Deploy-Engine` 里的 Docker，与 Windows 上的 Docker Desktop 不是同一个，不要用后者的容器列表判断服务是否存在 |
| 用户入口 | 主机 `:18080`，由**独立的 Nginx 入口容器**提供。它不是 Compose 的 frontend 容器，只更新 Compose frontend 不会改变用户入口。它同时接在 Compose 的服务网络和 Docker 默认网络上，端口转发靠后者；更换它时新容器要接入同样的网络 |
| 运行形态 | 一个 Docker Compose 项目，六个服务：app、frontend、docreader、redis、milvus、neo4j。PostgreSQL、Embedding 适配器和入口 Nginx 是项目外的独立容器 |
| 镜像命名 | app：`local/octo-weknora-app:<分支>-<提交>-anydoc`；ui：`local/octo-weknora-ui:<分支>-<提交>`；docreader：`local/octo-weknora-docreader:<分支>-<提交>`。app 的 `-anydoc` 后缀表示带 anydoc 解析器的构建，以实际 tag 为准 |
| Embedding 适配器 | `deploy/octo/`，监听 `:8090`，上游地址由 `OCTO_EMBEDDING_UPSTREAM` 指定（[deploy/octo/README.md](../../deploy/octo/README.md)） |
| 文档站 | `/srv/www/weknora/releases/<id>`，website-docs 独立发布。是否在对外服务，仓库内没有记录 |
| 开机自启 | 由 Windows 计划任务和 WSL 内的服务拉起，名称见私有资料 |

容器名、Compose 配置路径和访问方式没有入库，见文末对照表。

## 数据库与迁移

- 生产 PostgreSQL：版本化迁移，目录是 `migrations/versioned/`。截至 2026-12-06，生产最新已应用版本是 **142**。
- 生产环境变量：`AUTO_MIGRATE=false`、`DISABLE_REGISTRATION=true`、`OCTO_PRESERVE_DELETING_KNOWLEDGE=true`。
- 磁盘：生产 Linux 环境在宿主的一个虚拟盘文件里，删除文件只释放 Linux 内部的空间。每次上线和回滚后按 [上线流程](release-procedure.md) 的“清理”一节跑 `deploy/octo/release-clean.sh`；它的环境配置（Compose 工程名、工作根目录、保留名单和天数）在部署机上，位置见文末私有资料对照表。虚拟盘只有停机压缩才缩小，安排计划和风险见该节。Windows 的 `wsl --manage --set-sparse` 是实验功能，有损坏报告，不要在生产上打开。
- Wiki 整页重写的输入上限：`WEKNORA_WIKI_REWRITE_MAX_INPUT_BYTES`，生产已设置，取值见 [发布记录](releases.md)；`0` 表示不启用。超限的重写不调用模型、直接报错，现有页面保持不变。
- 迁移由独立的 `migrate` 命令行工具执行。应用启动时的迁移守卫会被独立工具和 `AUTO_MIGRATE=false` 绕过，不要依赖它兜底，详见 [构建与部署](deploy.md)。
- SQLite（桌面版和测试用）：版本常量在 `internal/database/migration_sqlite_versioned_schema_test.go`，当前是 60。

## 备份与归档位置

- 切换前备份：`compose.before-<提交>.json` 和 `pg-before-<提交>.sql.gz`，做法见 [上线流程](release-procedure.md#备份)。
- 归档根目录：`/srv/octo-ops-final-staging/`、`/srv/octo-isolated-20261027/`、`/srv/octo-tech-blue-03cfa76b3/`、`/srv/octo-yewen-7140075b2/`。
- 向量库恢复快照：`recovery/milvus-20261120T082254Z/etcd.db`（Milvus + etcd）。

更早的备份目录记录在私有资料里。恢复点以服务器上的目录为准，使用前先核验它们是否还在。

## 回查

每次上线后的回查清单只有一份，在 [上线流程](release-procedure.md#回查)。

## 数据规模参考

截至 2026-12-06：知识库 11 个，文档约 1050 篇。

## 私有资料

`本地运维资料/` 在仓库根目录，不入库。它保存设备拓扑、操作记录和运维脚本，含敏感信息：不要推送，换机或备份时单独处理。

下面这些参数只在私有资料里，已跟踪文档一律用占位符指过去：

| 需要什么 | 去哪里找（都在 `本地运维资料/` 里） |
|---|---|
| 访问方式、Compose 配置路径、容器名、开机自启的服务名 | `接手手册.md` 第 4 节 |
| 只读巡检命令和故障对照表 | 同上，第 5 节 |
| 恢复点位置、切换与回滚脚本的说明和边界 | 同上，第 6 节 |
| 历次上线的镜像 ID、配置备份位置和回退边界 | `生产操作记录.md` |
| Embedding 适配器的上游与切换脚本 | `沙箱与向量并发.md` |
| 沙箱虚拟机的运维 | `沙箱部署与运维.md` |
| 服务器目录的挂载服务 | `资料空间与服务器同步.md` |
