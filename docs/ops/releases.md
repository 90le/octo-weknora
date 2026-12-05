# 发布与上线记录

> 维护期开始（2026-12-05）后，每次上线在本文件**追加一条**；历史流水见 [docs/history/OCTO-STATUS.md](../history/OCTO-STATUS.md)（已冻结）。
> 每条格式：日期 · PR / commit · 镜像 tag · 迁移状态 · 验收情况 · 遗留事项。

## 2026-12-05

- PR [#185](https://github.com/90le/octo-weknora/pull/185)（merge commit `a2e6a563d`）合入 `main`：生产线 `feat/octo-ops-final` 的全部内容进入 `main`，CI 7 项全绿。
- 状态：**未发布、未部署**。合并后的 `main` 与当前生产构建不同（含 `main` 独有改动与一轮 lint / 格式修复），从该版本发版需要单独走验收。
- 版本：`VERSION` 切换为 Octo 独立版本线 `1.0.0`；尚未打 tag、未构建发布镜像。发布记录见 [CHANGELOG.md](../../CHANGELOG.md)。
