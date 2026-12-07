# 从上游移植改动

本文是把 Tencent/WeKnora 的修复或功能搬进业问 Octo 的流程。Octo 的基线是上游 v0.8.3，之后没有合入过上游版本，也不做例行的全量合入，见 [开发流程](development.md#9-与上游的关系)。

搬之前先接受一个事实：Octo 在基线之上新增或改过上千个文件，而产品身份（产品名、标志、界面文案）是写死在代码里的。整包合并 `upstream/main` 必然大面积冲突，解决冲突时很容易把“业问”改回“WeKnora”。所以只按本文逐个提交搬。

## 1. 拿到上游的对象

上游的提交在本地的 `upstream` 远端里。没有这个远端时添加一次：

```bash
git remote add upstream https://github.com/Tencent/WeKnora.git
git fetch upstream --tags
```

## 2. 评估这一个提交

```bash
python3 scripts/upstream_touch.py <提交>            # 单个提交
python3 scripts/upstream_touch.py v0.9.0..v0.9.1     # 一个范围
```

报告把提交碰到的路径按风险分类：

| 分类 | 含义 | 处理 |
|---|---|---|
| `identity` | 产品身份文件 | 冲突时保留 Octo 一侧，不整体采用上游文件 |
| `migration` | 数据库迁移 | 重新编号，见第 4 节 |
| `workflow` | CI 配置 | 保留 fork 的守卫条件和工作流 |
| `fork-owned` | `VERSION`、`CHANGELOG.md` 等描述本仓库的根文件 | 保留 Octo 的版本 |
| `octo-modified` | Octo 也改过的上游文件 | 冲突时对照两边的意图，逐段合 |
| `octo-removed` | Octo 已删除的文件 | 保持删除，除非有明确理由恢复 |
| `octo-only` | 只在本仓库存在的路径 | 保留 Octo 的 |
| `untouched` | Octo 没改过 | 可以直接采用上游的 |

再看三件事：它依赖不依赖别的前置提交；它带的测试是否一起搬；它解决的问题在 Octo 里是否真的存在。上游的提交解决的是上游的问题，搬过来以后要在 Octo 的行为上重新确认。

## 3. 搬运

从最新的 `origin/main` 切出 `fix/upstream-<主题>` 或 `feat/upstream-<主题>`，然后：

```bash
git cherry-pick -x <提交>
```

`-x` 会在提交说明里记下来源提交。范围大时用 `git cherry-pick -x <起点>..<终点>`，但范围越大越接近整包合并，要逐个提交停下来评估。

不要做的事：

- `git merge upstream/main`。
- 用上游文件整体覆盖 `frontend/src/i18n/locales/`、`frontend/index.html`、`.github/workflows/` 或 `migrations/`。
- 为了让测试通过而删掉 Octo 的测试。

## 4. 冲突

- **`identity`**：保留 Octo 一侧，再把上游新增的文案键补进来。键要补齐，值用 Octo 的说法；六个语言文件都要过一遍。
- **`migration`**：上游在 v0.8.3 之后新增的迁移，编号会和 Octo 的撞。把文件改名为当前最大号加一，PostgreSQL 和 SQLite 成对添加，并在迁移文件开头的注释里写上游的原编号。`internal/database/migration_sqlite_versioned_schema_test.go` 里的期望版本和 [运维手册](../ops/runbook.md) 里的版本号要同步，`scripts/check_docs.py` 会核对这两处。
- **`workflow`**：保留 `github.repository == 'Tencent/WeKnora'` 守卫，以及 `octo-*.yml`、`docs-check.yml` 和 `client.yml`。
- **Octo 专属的包**（`internal/im/octo/`、`internal/octobusiness/`、`internal/octointegration/`、`deploy/octo/`）：以 Octo 为准。

## 5. 验证

先跑两个守卫，任何一步不过都不开 PR：

```bash
python3 scripts/check_octo_identity.py   # 产品身份和 fork 专属配置没有被改回
python3 scripts/check_docs.py            # 断链、版本号、文档引用的数值
```

然后：

- CI 全绿。`Octo identity guard` 在每个 PR 上运行；`Octo scope isolation`、`Octo IM adapter`、`Octo draft visibility guard` 和 `App` 里的迁移加载测试按改动的路径运行。
- 行为按功能验证，参照[上线流程](../ops/release-procedure.md#按本次改动选查)。

自动化测试通过不等于行为没有变。

## 6. 记录

- 提交说明保留 `cherry picked from commit …`，标题按 Conventional Commits。
- 用户能感知的变化写进 `CHANGELOG.md`，注明上游提交。
- 之后照常走 PR、合并和[上线流程](../ops/release-procedure.md)。

## 身份清单在哪

`scripts/check_octo_identity.py` 是产品身份的唯一清单：浏览器标题、品牌图片、六个语言文件、问答助手的自我介绍、系统提示词，以及 fork 专属的配置，逐条列出。有意改产品名或标志时，在同一个提交里改代码和这份清单。
