---
name: octo-upstream-port
description: "把 Tencent/WeKnora 上游的修复或功能搬进业问 Octo 时使用：先看这个提交会碰到 Octo 的哪些文件，再按规则 cherry-pick 和解决冲突，最后跑产品身份守卫。用户提到合并上游、同步上游、跟进上游、移植上游提交、cherry-pick 上游，或要搬上游的某个功能或修复时先加载它。"
---

# 从上游移植改动

先完整读 [从上游移植改动](../../../docs/workflow/upstream.md)，按它执行。本文只列最容易出事的地方。

## 先接受的事实

- Octo 的基线是上游 v0.8.3，之后没有合入过上游版本。**不做整包合并**，只逐个提交 `git cherry-pick -x`。
- 产品身份（“业问”、标志、界面文案）写死在代码里，没有配置项。整包采用上游文件会把它换回 WeKnora，而且其它测试照样全绿。
- 上游在 v0.8.3 之后新增的迁移，编号和 Octo 的撞车。

## 顺序

1. `git fetch upstream --tags`，然后 `python3 scripts/upstream_touch.py <提交>`，看它会碰到 Octo 的哪些文件。
2. 从最新的 `origin/main` 切分支，`git cherry-pick -x <提交>`。
3. 解决冲突：`identity`、`fork-owned`、`workflow`、`octo-only` 保留 Octo 一侧；`migration` 重新编号到当前最大号加一，PostgreSQL 和 SQLite 成对；`octo-modified` 对照两边的意图逐段合。
4. `python3 scripts/check_octo_identity.py` 和 `python3 scripts/check_docs.py` 都通过，再开 PR。

## 不要做的事

- `git merge upstream/main`。
- 用上游文件整体覆盖 `frontend/src/i18n/locales/`、`frontend/index.html`、`.github/workflows/`、`migrations/`。
- 为了让测试通过而删掉 Octo 的测试。
- 上游的提交解决的是上游的问题。搬过来以后行为要重新确认，自动化测试通过不等于行为没变。
