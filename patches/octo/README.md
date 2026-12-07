# 草稿可见性补丁来源说明

本目录保存基于上游基线恢复的草稿可见性补丁：`draft-visibility.patch` 保留原始 diff，对应实现已合入 `internal/application/service/`，原始测试源码保留为 `.go.txt` 并在服务包内提供可运行测试。

该补丁防止停用或未发布的手工文档残留索引命中出现在检索结果与父/邻段上下文补全中，在主结果截断前校验文档发布状态。

该能力依赖于启用 CGO（`pg_query` SQL 解析）的环境，合并或部署前须在具备 C 编译器的环境或 CI 中执行聚焦验证：

```sh
go test ./internal/application/service -run 'TestDraftKnowledgeVisibility|TestDraftExcludedFromPrimaryAndEnrichmentResults' -count=1
```
