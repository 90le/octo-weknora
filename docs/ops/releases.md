# 发布与上线记录

> 维护期开始（2026-12-05）后，每次上线在本文件**追加一条**，回滚同样记一条。条目模板和回查清单见 [上线流程](release-procedure.md)。历史流水见 [进度日志](../history/OCTO-STATUS.md)（已冻结）。
> 每条格式：日期 · PR / commit · 镜像 tag · 迁移状态 · 验收情况 · 遗留事项。迁移状态记作 `<版本>|<dirty>`，例如 `141|f` 表示版本 141、没有未完成的迁移。

## 2026-12-05

- PR [#185](https://github.com/90le/octo-weknora/pull/185)（merge commit `a2e6a563d`）合入 `main`：生产线 `feat/octo-ops-final` 的全部内容进入 `main`，CI 7 项全绿。
- 后继：生产已切换到 PR [#186](https://github.com/90le/octo-weknora/pull/186) 的构建（`382b35412`），因此 #185 的代码已随该构建上线；`1.0.0` 版本本身仍未单独发布。
- 版本：`VERSION` 切换为 Octo 独立版本线 `1.0.0`；尚未打 tag、未构建发布镜像。发布记录见 [CHANGELOG.md](../../CHANGELOG.md)。
- PR [#186](https://github.com/90le/octo-weknora/pull/186)（merge commit `382b35412`）合入 `main`：群聊引用文件/图片时 Bot 可读取被引用附件；零数据库迁移、无前端改动；CI 4 项检查通过。
- 上线：2026-12-05 12:09 CST 切换 `app` 镜像 `local/octo-weknora-app:octo-quoted-attachment-382b35412-anydoc`，前端沿用 `local/octo-weknora-ui:octo-ops-final-1addf2fd6`；数据库迁移保持 `141|f`；`/health` 200、注册接口 403、未授权接口 401，3 个渠道在线且无异常断连。
- 遗留：真实 Octo 群「引用文件 + @秒针业问」的端到端验收仍待用户完成；本次上线未向真实群外发测试消息。
