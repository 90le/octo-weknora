# 业问 Octo（octo-weknora）

业问（Octo）是基于 [Tencent/WeKnora](https://github.com/Tencent/WeKnora) 二次开发的企业知识问答产品（内部项目，fork：[90le/octo-weknora](https://github.com/90le/octo-weknora)）。在上游 RAG 知识问答的基础上，本 fork 主要增加了：

- **Octo IM 渠道与 Web 互通**：企微 / 秒针业问渠道接入，Web 端回复桥、人工回复、定时报告与多目标投递
- **知识运营工作台（v3–v5）**：问题反馈闭环、回答质量复核、报告中心、AI 分诊、归档 / 回收站生命周期
- **Wiki 知识库**：词条生成与摄取队列、去重与实体索引
- **通道运行时事件与自愈**：通道被踢下线的事件记录与自动恢复（迁移 `000139`–`000141`）
- **Agent 沙箱增强**：授权知识库 `resource://` 读取、图片 / OCR 资产检索、executive-pptx 技能与 pro-pptx 沙箱镜像

上游 WeKnora 的功能说明见 [website-docs/](website-docs/README.md) 与 [上游仓库](https://github.com/Tencent/WeKnora)。

当前版本：**1.0.0**（`main` 已合并，未发布、未部署；版本号已切换为 Octo 独立版本线）。变更记录见 [CHANGELOG.md](CHANGELOG.md)。

## 文档

| 主题 | 文档 |
|---|---|
| 产品需求（权威） | [docs/product/requirements.md](docs/product/requirements.md) |
| 架构与 Octo↔WeKnora 边界 | [docs/product/architecture.md](docs/product/architecture.md) |
| 知识运营工作台与运维界面 | [docs/product/knowledge-ops.md](docs/product/knowledge-ops.md) |
| 配置与数据源接入 | [docs/product/configuration.md](docs/product/configuration.md) |
| 构建与部署 | [docs/ops/deploy.md](docs/ops/deploy.md) |
| 运维手册 / 回滚 / 日常维护 | [docs/ops/runbook.md](docs/ops/runbook.md) · [docs/ops/rollback.md](docs/ops/rollback.md) · [docs/ops/maintenance.md](docs/ops/maintenance.md) |
| 开发流程（分支/提交/PR/CI/合并） | [docs/workflow/development.md](docs/workflow/development.md) |
| 发布与上线记录 | [docs/ops/releases.md](docs/ops/releases.md) |
| 版本记录 | [CHANGELOG.md](CHANGELOG.md) |
| 历史归档 | docs/history/（含已冻结的 OCTO-STATUS） |

## 本地开发

```bash
# 后端（Go 1.26，与 CI 一致；部分测试依赖 CGO）
go build ./cmd/server
go test ./internal/...

# 前端
cd frontend && npm ci && npm test && npm run build

# 本地环境
./scripts/dev.sh        # 也可用 quick-dev.sh / start_all.sh，或 docker compose
```

提交与合并规范见 [docs/workflow/development.md](docs/workflow/development.md)；Git 钩子可选安装：`./scripts/install-git-hooks.sh`。

## 部署与运维

- 构建与部署契约：[docs/ops/deploy.md](docs/ops/deploy.md)
- 生产环境事实与回查清单：[docs/ops/runbook.md](docs/ops/runbook.md)
- 回滚：[docs/ops/rollback.md](docs/ops/rollback.md)；日常维护：[docs/ops/maintenance.md](docs/ops/maintenance.md)
- 上线记录：[docs/ops/releases.md](docs/ops/releases.md)

## 许可与上游

本项目继承上游 Apache-2.0 许可，保留 [LICENSE](LICENSE)、[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)、[SECURITY.md](SECURITY.md)。上游原始 README（英文/中文/日文/韩文）可在 Git 历史与上游仓库查看。
