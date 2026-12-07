---
name: octo-upstream-port
description: "把 Tencent/WeKnora 上游的修复或功能搬进业问 Octo 时使用：先评估碰撞分类，再逐提交 cherry-pick、重编迁移并跑身份与文档守卫。"
---

# 从上游移植改动

完整流程见 [从上游移植改动](../../../docs/workflow/upstream.md)。

## 1. 先评估碰撞与当前迁移号

```bash
git fetch upstream --tags
python3 scripts/upstream_touch.py <提交或范围>
python3 scripts/ai_context.py --migrations
```

## 2. 按分类处理冲突

1. 从最新 `origin/main` 切分支 `fix/upstream-<主题>` 或 `feat/upstream-<主题>`，逐提交 `git cherry-pick -x <提交>`。
2. 冲突取舍规则：
   - `identity` / `fork-owned` / `octo-only`：保留 Octo 一侧（涉及 i18n 文案时保留 Octo 品牌并补全 6 个语言文件新增键）。
   - `workflow`：保留 `github.repository == 'Tencent/WeKnora'` 守卫，以及 `octo-*.yml`、`docs-check.yml`、`client.yml`。
   - `migration`：使用 `ai_context.py --migrations` 给出的下一对编号，PG 与 SQLite 成对添加并在文件头注释写明上游原编号，同步更新 `migration_sqlite_versioned_schema_test.go` 与 `docs/ops/runbook.md`。
   - `octo-modified`：对照两边意图逐段合并。

## 3. 严禁事项

- 严禁 `git merge upstream/main`；严禁整体覆盖 `frontend/src/i18n/locales/`、`frontend/index.html`、`.github/workflows/`、`migrations/`。
- 严禁为通过测试而删除或放宽 Octo 既有守卫测试。

## 4. 守卫验证与记录

```bash
python3 scripts/ai_verify.py
```

上游提交解决的是上游问题，合入前必须在 Octo 对应入口和行为上重新核验，并在 `CHANGELOG.md` 注明上游提交号。
