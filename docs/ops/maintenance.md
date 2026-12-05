# 日常维护

定期或不定期要做的检查。上线相关的操作在 [上线流程](release-procedure.md)。

## 备份

- 每次上线前必须备份，做法见 [上线流程](release-procedure.md#备份)。
- 定期核对归档目录的磁盘占用：单份 PostgreSQL 导出为 197–383 MB，累积较快。
- 仓库内没有定期备份、异机副本和恢复演练的成文约定，现状见 [运维手册](runbook.md) 的私有资料对照表。

## 向量库（Milvus + etcd）

- 容器重启策略是 `unless-stopped`。Milvus 可能因 etcd 落盘延迟退出后不自动恢复，到应用启动时才暴露；日常检查要核对它的容器状态。
- 恢复用的 etcd 元数据快照在归档目录的 `recovery/` 下，位置见 [运维手册](runbook.md) 的“备份与归档位置”；恢复步骤见 [进度日志](../history/OCTO-STATUS.md#2026-11-20-milvus-中断与本地文件增量恢复生产)。

## 渠道健康

- 已启用的渠道是否在线，在管理页查看。出现异常先看渠道的运行事件（`internal/im` 的 runtime events）：在“渠道接入 → Bot 详情”的“连接异常与恢复记录”里，Octo 渠道才有这一节。
- 渠道被踢下线后有自动恢复（kick self-healing，`internal/im/octo_recovery.go`），恢复间隔有上下限。

## 沙箱

- 沙箱虚拟机的准入插件限制最多 4 个容器同时运行，见 [deploy/octo/SANDBOX-ARTIFACTS.md](../../deploy/octo/SANDBOX-ARTIFACTS.md) 和同目录的 `sandbox-limit.py`。
- pro-pptx 使用独立的沙箱镜像，定义在 `deploy/octo/sandbox-pro-pptx.Dockerfile`。

## 文档站

website-docs 独立于主服务发布。仓库这边在 `website-docs/` 目录里执行：

1. `npm run setup` 安装文档站和首页的依赖。
2. `npm run build` 构建并检查（文档链接、Mermaid 图、站点结构），产物在 `static-site/`：首页加 `/docs/`。
3. `npm run package:site` 再检查一遍并打成 `releases/weknora-site-v<版本号>.tar.gz`，版本号取自 `website-docs/VERSION`。

包在服务器上放在哪里、入口怎么切换、怎么回退，属于部署环境，不在仓库里。私有资料对照表里没有这一项时，先向维护者要这几步，不要自己猜路径。

## 本地运维资料目录

仓库根目录的 `本地运维资料/` 是本机私有目录，由 `.gitignore` 排除。它保存设备拓扑、操作记录和运维脚本，含敏感信息：不要推送，也不要写入任何生产数据存储。目录结构和备份方法写在它自己的 `README.md` 里。
