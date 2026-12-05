# 日常维护

## 备份

- 每次上线前强制：compose 配置 + PostgreSQL 全量（`pg-before-<id>.sql.gz`），见 [deploy.md](deploy.md)。
- 定期核对归档根目录磁盘占用：单份 pg dump 197–299 MB，累积较快。

## 向量库（Milvus + etcd）

- 容器重启策略 `unless-stopped`。
- 最近恢复快照：`recovery/milvus-20261120T082254Z/etcd.db`；恢复步骤参考当时交接记录（`docs/history/OCTO-STATUS.md` 2026-11-20 前后条目）。

## 渠道健康

- 秒针业问、企业微信渠道的在线状态在管理页查看；异常先看通道运行时事件（`internal/im` 的 runtime events，管理端 Runtime Queues 页面）。
- 通道被踢下线有自动恢复策略（kick self-healing，`internal/im/octo_recovery.go`），恢复间隔有上下限。

## 沙箱

- 沙箱 VM 准入插件限制最多 4 个容器（`deploy/octo/SANDBOX-ARTIFACTS.md` 与 `sandbox-limit.py`）。
- pro-pptx 使用独立沙箱镜像（`deploy/octo/sandbox-pro-pptx.Dockerfile`）。

## 文档站

- website-docs 独立于主服务发布：构建 tar 包 → 服务器新目录 `/srv/www/weknora/releases/<id>` → 切换入口。

## 本地运维资料目录

- 仓库根目录的 `本地运维资料/` 是本机私有目录（`.git/info/exclude` 排除），含交接、评审、脚本与少量敏感信息；不得推送到远程仓库，不得写入任何生产数据存储。
