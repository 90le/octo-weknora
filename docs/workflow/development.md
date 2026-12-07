# 开发流程（维护期）

> 适用范围：octo-weknora fork 的日常开发与发布。向 Tencent/WeKnora 上游贡献不适用本文。

## 0. 一个任务从头到尾

1. **弄清需求。** 谁用、做什么动作、期望什么结果、哪些不做。产品需求写进 [需求地图](../product/requirements.md)，新需求接着编号；缺陷修复不用写。
2. **在分支上实现。** 代码和测试一起改。中间状态靠提交和 PR 描述承载，不在仓库里写计划或进度文件。
3. **同步文档。** 按根目录 `AGENTS.md`“文件与文档”里的表逐项核对，`python3 scripts/check_docs.py` 和 `python3 scripts/check_octo_identity.py` 通过。
4. **开 PR，等检查，合并。** 见第 4、5 节。
5. **上线。** 按 [上线流程](../ops/release-procedure.md) 做，在 [发布记录](../ops/releases.md) 记一条；没验收完的登记到 [验收台账](../ops/acceptance.md)。
6. **交接。** 在对话里报告做了什么、验证了什么、没验证什么。临时文件只留在 `.scratch/`。

## 1. 分支

- 从最新 `origin/main` 切出。
- 命名：`<type>/<主题>`，type 与提交类型取同一组词（见第 2 节），例如 `ci/compose-smoke`、`chore/dependabot-groups`。一次 PR 只做一个主题。
- 大范围集成（把一条生产线分支合回 main）走集成分支：`merge/<分支名>-into-main`。
- Dependabot 自己建的 `dependabot/*` 分支不改名，照常走 PR。

## 2. 提交

- Conventional Commits：`type(scope): subject`。type 取 `feat` / `fix` / `docs` / `style` / `perf` / `refactor` / `test` / `ci` / `chore`。
- 过程性记录不再单独提交 `docs(status)`：上线与验收记录写进 [docs/ops/releases.md](../ops/releases.md)。

## 3. 本地检查（提交前）

- Go：`gofmt -l .` 无输出；gofumpt 干净；有条件时 `go build ./...` 与 `go test ./...`。
- 前端：`npm run type-check`、`npm test`、`npm run build`。
- 行宽：Go 源码 120 列（tab=4）。确实拆不开的行（JSON schema tag、原始 prompt 字面量、多行 SQL fixture）可用 `//nolint:lll // 原因`，仓库已有此惯例。
- Git 钩子可选：`./scripts/install-git-hooks.sh`（pre-commit 做格式、文档和身份检查，pre-push 镜像 CI 快查）。哪些机器不该装，见 [上手指南](onboarding.md#git-钩子装不装)。
- 文档和身份：`python3 scripts/check_docs.py`、`python3 scripts/check_octo_identity.py`。装了 Git 钩子后，提交时会自动运行这两个检查。

## 4. PR 与 CI

- PR 标题遵循 Conventional Commits（模板见 `.github/pull_request_template.md`）。
- 检查项（`main` 受保护：改动只能经 PR 进入，`Docs check` 和 `Octo identity guard` 是必需检查；其余检查要通过才合并，因路径过滤而没有触发的检查除外）：
  - **Format, vet, test, and build**：许可证打包脚本、gofmt、model-catalog 校验、Git 钩子测试、go vet / test、`go build ./cmd/server`
  - **Test, type-check, and build**：前端 npm ci / test / type-check / build，以及 Docker 多阶段镜像
  - **golangci-lint (.)**：lll（120 列）、govet、revive；formatter 为 gofmt + gofumpt
  - adapter、scopes、detect lint modules
  - Octo 守卫：draft visibility、IM adapter、scope isolation
  - **Docs check**：每个 PR 都运行 `python3 scripts/check_docs.py`，检查断链、版本号是否一致、敏感信息、文档里引用的代码数值、环境变量名、配置指南里的界面名称和 CI 检查名，以及文件布局（未登记的说明文件、临时目录里的文件）。同一个作业还检查 shell 脚本和文档站脚本的语法，以及文档站的内部链接
  - **Octo identity guard**：每个 PR 都运行 `python3 scripts/check_octo_identity.py`，检查产品名、标志、界面文案和 fork 专属的配置没有被改回上游的样子
  - **Octo compose config**、**Octo compose smoke**：改动 Compose 模板或迁移的 PR 上运行。前者解析模板，后者拉起使用公共镜像的服务，并在空库上把迁移应用到最新版本
  - **Client SDK tests**：改动 `client/` 的 PR 上运行。`client/` 是独立的 Go 模块，主应用的测试和 lint 都不包含它
  - 路径过滤的检查（helm/**、cli/**、docreader、anydoc 等）只在对应路径变更时运行；docreader 的改动还会构建并启动解析器镜像，在镜像里以它自带的用户做一次隔离下的 LibreOffice 转换，再跑 Go 客户端测试
- golangci-lint 只检查相对合并基线新增的行（`--new-from-merge-base=<base>`）。**注意 CI 输出按每类问题 3 条、每个 linter 50 条截断**：显示 3 条同类问题往往意味着更多。修完显示的条目后，先在本地复查再推送，命令与 CI 相同：
  ```bash
  golangci-lint run --new-from-merge-base=<base> ./...
  ```
- 类型相关的 lint 本地跑不了（见第 8 节），以 CI 结果为准；这时本地只能加 `--fast-only --enable-only=lll` 查行宽。

### 检查失败、冲突和撤销

- **必需检查失败**：打开失败作业的日志，在分支上修好再推，等检查重新跑完。确认是运行环境或网络抖动时，用 `gh run rerun <run-id> -R 90le/octo-weknora` 重跑。不要为了变绿去削弱检查，也不要绕过 PR 直接推 `main`。
- 解析器的 `test_large_pdf_buffers_are_released_after_rpc` 偶发失败，固定在 `concurrent ReadStream` 一步（并发两个大请求后占用略超 32 MiB）。这是上游测试自身的不稳定：上游自己的 CI 里也有同样的失败，出现在与 PDF 无关的分支上。整次运行只有这一个测试失败时，按上一条重跑；不要改阈值，也不要跳过解析器测试。
- **与 `main` 冲突**：在分支上 `git merge origin/main`，解决冲突后推送。用合并，不用 rebase：仓库只用 merge commit，rebase 会改写已经推送的历史。Dependabot 的 PR 不自己改，评论 `@dependabot rebase`。
- **撤销已合并的 PR**：从 `origin/main` 切 `fix/*` 分支，`git revert -m 1 <合并提交>`，照常开 PR。改动已经上线的，先按 [回滚流程](../ops/rollback.md) 处理生产，并在 [发布记录](../ops/releases.md) 记录。

### 依赖安全更新

- Dependabot 开的安全更新 PR 和普通 PR 一样处理：看清改了什么，等检查，用 merge commit 合并。安全更新按依赖清单分组，一个清单的修复合成一个 PR（见 `.github/dependabot.yml` 的 `groups`）；同一个锁文件还是有几个 PR 时一个一个合，其余的等它重新对齐主线（评论 `@dependabot rebase`）。
- CI 不覆盖的目录（`website-docs/`、`scripts/wemm-transformers/`）里，检查通过只说明没碰坏别的东西，不说明那个目录自己还能用。合并前自己判断要不要在本机验证。
- `website-docs/` 里 vite、esbuild 和 minimatch 的告警只影响开发服务器的本机运行和代码检查工具，不影响构建出来的静态站点。它们被 vitepress 等依赖的版本范围锁住，在这些依赖发布允许修复版本的发行版之前修不了。不要把文档站的开发服务器（`npm run dev`）暴露给不可信网络。
- `scripts/wemm-transformers/requirements.txt` 的版本与模型卡和验证过的服务环境对应。升级它要在目标环境用真实模型跑一遍 `smoke_test.py`，然后自己开 PR；它的 Dependabot PR 不要直接合。
- 大版本升级（例如把前端的 mermaid 从 11 升到 12）不由 Dependabot 的 PR 决定：先确认它带来的行为变化有人验证（图表渲染），再合。
- 文档解析器运行在 Python 3.13 上，基础镜像在 `docker/Dockerfile.docreader`，`docreader/pyproject.toml` 的 `requires-python` 和 `docreader/uv.lock` 与它保持一致。Pillow 这类库的修复版本只支持较新的 Python：`uv lock` 升不上去时先看这一项，而不是停在旧版本。

## 5. 合并

- 只用 merge commit（与仓库历史一致），不 squash、不 rebase。仓库设置里已关闭另外两种合并方式。
- 不能直接推送 `main`：分支保护要求 `Docs check` 和 `Octo identity guard` 通过，并对管理员同样生效；仓库规则集要求所有改动经 PR 进入，没有设置绕过者。强制推送和删除 `main` 也被拒绝。PR 合并后远端分支自动删除。
- 集成分支的冲突取舍（例如状态文档两边都新增了小节）在 PR 描述里写明。

## 6. 上线、记录与回滚

- 上线五步：**备份 → 迁移 → 切换 → 回查 → 记录**。操作步骤和回查清单见 [docs/ops/release-procedure.md](../ops/release-procedure.md)，发布约束见 [docs/ops/deploy.md](../ops/deploy.md)。
- 每次上线在 [docs/ops/releases.md](../ops/releases.md) 追加一条：日期、PR/commit、镜像 tag、迁移状态、验收情况、遗留事项。
- 回滚按 [docs/ops/rollback.md](../ops/rollback.md)；回滚后同样要在 releases.md 记录。

## 7. 版本号

- Octo 使用独立的 SemVer 版本线，不再跟随上游 WeKnora。根 `VERSION` 是唯一事实来源；`website-docs/VERSION`、前端/文档站 `package.json`、Helm 的 `appVersion` 和 chart `version` 必须同步更新。`scripts/check_docs.py` 会核对这几处是否一致。
- 只在准备发布时改版本号；日常合并和上线记录不靠改 `VERSION` 表示。
- `CHANGELOG.md` 只记录 Octo 的变化；上游历史在 [docs/history/CHANGELOG-upstream.md](../history/CHANGELOG-upstream.md)。
- 发布顺序：更新 `VERSION` 与 `CHANGELOG.md` → CI 全绿 → 打 `v<版本号>` tag → 构建镜像 → 按 [发布记录](../ops/releases.md) 记录。版本号变更本身不等于已发布。
- 打 tag 由维护者执行，或由维护者明确同意的代理代为执行，打在合入版本号改动的那个提交上：`git tag -a v<版本号> -m "<版本号>" <合并提交>`，然后 `git push origin v<版本号>`。`CHANGELOG.md` 里这一版的代码基线写的就是这个提交。
- 在这个仓库里推 tag 不触发任何构建：上游的发布流水线只在上游仓库运行（见 [构建与部署](../ops/deploy.md) 的“不属于 Octo 交付路径的部分”）。镜像按构建与部署文档在部署网络里手动构建。

## 8. 本地环境注意事项（没有 C 编译器的 Windows 开发机）

- 本机无 C 编译器：`go build ./...` 会在 `internal/utils`（pg_query，cgo）失败，`go build ./cmd/server` 同样依赖它；类型相关的 golangci-lint 规则本地不可用。这些交给 CI，或者在 Linux、WSL 上运行。
- 前端 `vue-tsc` / `vite build` 在可用内存约 2.5GB 时会 OOM：构建与类型检查依赖 CI。
- Windows 下 `core.autocrlf=true`：比较内容用 `git diff`，不要逐字节比较工作区文件。
- `本地运维资料/`（仓库根目录）是本机私有目录，由 `.gitignore` 排除；不要提交或推送。已跟踪文档需要其中的值时用占位符，并指向 [运维手册](../ops/runbook.md) 的私有资料对照表。什么该留在本机，见 [上手指南](onboarding.md#4-本机与仓库的边界)。

## 9. 与上游的关系

- 基线是上游 Tencent/WeKnora v0.8.3（2026-10-14）。此后没有再合入过上游的版本，模块路径保持 `github.com/Tencent/WeKnora` 不变。
- 不做例行的上游全量合入，也不 `git merge upstream/main`。需要上游的某个修复或功能时，按 [从上游移植改动](upstream.md) 逐个提交移植，再按本文的流程走 PR。先用 `python3 scripts/upstream_touch.py <提交>` 看它会碰到 Octo 的哪些文件；Octo 改动过的区域见 [架构](../product/architecture.md) 的“代码分布”。
- 上游在 v0.8.3 之后新增的迁移，编号会和 Octo 的撞（Octo 从 PostgreSQL `000119`、SQLite `000037` 开始），移植时要重新编号。
- 产品身份和 fork 专属的配置由 `scripts/check_octo_identity.py` 守着：移植时保留 Octo 一侧，有意改动时在同一个提交里更新清单。
- 仓库里保留的上游发布流水线和交付配置（Docker Hub 镜像、Helm chart、根目录 Compose）不属于 Octo 的交付路径，见 [构建与部署](../ops/deploy.md)。
