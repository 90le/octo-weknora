# 文档入口

面向本产品（业问 Octo）的文档在 `docs/product/`、`docs/ops/`、`docs/workflow/`、`docs/history/`：

- `product/`：需求（权威）、架构、知识运营工作台设计、配置与数据源接入
- `ops/`：部署契约、运维手册（生产事实）、回滚、日常维护、发布记录
- `workflow/`：开发流程（分支 / 提交 / PR / CI / 合并）
- `history/`：冻结归档（OCTO-STATUS、OCTO-PLAN、v0.8.3 审计、原型稿）

上游 WeKnora 的产品、部署、API 和开发文档统一维护在 [website-docs](../website-docs/README.md)；历史内容可从 Git 历史查看。

- [常见问题与升级排障](../website-docs/01-getting-started/05-troubleshooting.md)
- [API 参考](../website-docs/04-api/01-api-overview.md)
- [开发指南](../website-docs/06-development/01-dev-guide.md)
- [迁移对应表与剩余依赖](../website-docs/MIGRATION.md)

本目录另保留以下工程资源：

- `docs.go`、`swagger.json`、`swagger.yaml` 与契约测试：参与后端编译和测试，生成物仍由 `make docs` 更新。
- `LITE.md`：Lite 发布包复制为离线 README。
- `images/`、`assets/`：README、Helm 等仍使用的图片资源。
- `poc/docker-sandbox/`：独立 Go 实验模块，保留源码和运行说明，不作为当前产品指南。

新的产品说明放 `docs/product/`，运维与流程说明放 `docs/ops/`、`docs/workflow/`；不要在此目录根部新增说明文件。
