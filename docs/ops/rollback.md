# 回滚流程

> 依据 [docs/ops/deploy.md](deploy.md) 的迁移分类与历史实践（见 [docs/history/OCTO-STATUS.md](../history/OCTO-STATUS.md)）整理。

## 第一步：判断本次上线的迁移类型

| 本次包含的迁移 | 回滚方式 |
|---|---|
| 纯新增（加表 / 加列，不改动旧结构） | 直接把 app + ui 切回上一对镜像；迁移如带 `down.sql` 可选执行 |
| 结构性（改列 / 改约束 / 数据改写） | 不能只切镜像：恢复最近的复查过的恢复点（见下） |

## 恢复点回滚步骤

1. 停 app 容器（必要时前端入口挂维护页）。
2. 恢复数据库：用切换前的 `pg-before-<id>.sql.gz` 恢复到切换前状态。
3. 恢复 compose 配置：`compose.before-<id>.json`。
4. 用旧镜像对启动；先确认旧镜像仍在本地（`local/octo-weknora-{app,ui}:<旧tag>`）。
5. 按 [runbook.md](runbook.md) 的回查清单逐项确认。

## 注意

- 迁移守卫在独立 `migrate` CLI / `AUTO_MIGRATE=false` 下不生效：回滚后再次启动不会自动补跑或撤销迁移，必须人工核对 `schema_migrations` 与镜像版本的匹配。
- 回滚完成后在 [releases.md](releases.md) 记录：时间、触发原因、回到的镜像与迁移版本。
- 向量库（Milvus / etcd）如受影响，使用 `recovery/` 下最近快照恢复（见 [maintenance.md](maintenance.md)）。
