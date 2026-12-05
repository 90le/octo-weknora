# 日常维护

定期或不定期要做的检查。上线相关的操作在 [上线流程](release-procedure.md)。

## 备份

- 每次上线前必须备份，做法见 [上线流程](release-procedure.md#备份)。
- 定期核对归档目录的磁盘占用：单份 PostgreSQL 导出为 197–383 MB，累积较快。
- 仓库内没有定期备份、异机副本和恢复演练的成文约定，现状见 [运维手册](runbook.md) 的私有资料对照表。

## 向量库（Milvus + etcd）

- 容器重启策略是 `unless-stopped`。2026-11-18 Milvus 因 etcd 落盘延迟退出，当时没有自动重启，次日应用启动时才发现。
- etcd 元数据快照保存在 `recovery/milvus-20261120T082254Z/etcd.db`，位置相对部署机上的归档目录。
- 经过和恢复步骤见 [进度日志](../history/OCTO-STATUS.md#2026-11-20-milvus-中断与本地文件增量恢复生产) 的 2026-11-20 条目。

## 渠道健康

- 已启用的渠道是否在线，在管理页查看。出现异常先看通道运行时事件（`internal/im` 的 runtime events，管理端的 Runtime Queues 页面）。
- 渠道被踢下线后有自动恢复（kick self-healing，`internal/im/octo_recovery.go`），恢复间隔有上下限。

## 沙箱

- 沙箱虚拟机的准入插件限制最多 4 个容器同时运行，见 [deploy/octo/SANDBOX-ARTIFACTS.md](../../deploy/octo/SANDBOX-ARTIFACTS.md) 和同目录的 `sandbox-limit.py`。
- pro-pptx 使用独立的沙箱镜像，定义在 `deploy/octo/sandbox-pro-pptx.Dockerfile`。

## 文档站

website-docs 独立于主服务发布：构建出 tar 包，上传到服务器上的新版本目录（位置见[运维手册](runbook.md#环境与入口)），再切换入口。

## 本地运维资料目录

仓库根目录的 `本地运维资料/` 是本机私有目录，由 `.gitignore` 排除。它保存设备拓扑、操作记录和运维脚本，含敏感信息：不要推送，也不要写入任何生产数据存储。目录结构和备份方法写在它自己的 `README.md` 里。
