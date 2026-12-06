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

## 2026-12-06

- 解析器镜像：PR #235（合并提交 `beb48c7b8`）把解析器的依赖升到修复版本，解析器从 Python 3.10 升到 3.13、Pillow 升到 13。镜像从 `main` 的 `495165694` 构建，之后 `main` 没有再改动解析器相关文件。切换条件来自 PR #244。
- 镜像：app `local/octo-weknora-app:octo-quoted-attachment-382b35412-anydoc`（未变），ui `local/octo-weknora-ui:octo-ops-final-1addf2fd6`（未变），docreader `local/octo-weknora-docreader:deps-py313-495165694`（`sha256:37436ac73c8d`）。
- 迁移：无，`141|f`。
- 切换：08:03 CST（00:03:28 UTC），只重建 docreader 容器。按[上线流程](release-procedure.md)里只替换解析器的条件执行，经维护者同意：没有未处理完的消息，没有排队或正在解析的文档，解析器两分钟内没有请求，离定时的同步触发有余量。切换时有一个数据源同步在运行、3 份文档在收尾，按规则保留。新容器约 6 秒就绪，应用容器随即能连上它。
- 验收（必查项，切换后 33 秒）：`/health`、首页和页面脚本 200；注册接口 403，未登录访问业务接口 401；app 保持关闭注册、不自动迁移、保留删除中的文档；`schema_migrations` 为 `141|f`；知识库 11 个、文档 1029 份（切换前 1028 份，期间新增一份）；应用日志没有 panic、fatal 和解析器错误；启用的渠道 Octo 2 个、企业微信 1 个，近 3 小时没有断连事件。
- 验收（选查，文档解析）：切换前用 32 份真实文档的匿名副本在不联网的临时容器里对比新旧镜像，结果一致。切换后 5 分钟内 2 份文档经新容器解析成功，第一份在切换后 64 秒；没有文档解析失败。
- 遗留：在界面上传一份 PPT 和一份 Word、确认解析结果正常，待用户完成。
