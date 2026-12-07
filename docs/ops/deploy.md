# 构建与部署

> 本文是部署契约：发布身份、替换边界、存储边界、切换前检查和切换后验收。逐步操作见 [上线流程](release-procedure.md)，当前运行版本和验收证据见 [发布记录](releases.md)。

---

## octo-weknora deployment contract

This is the deployment contract, not a live release snapshot. The active revision, cutover result and acceptance evidence are maintained in [releases.md](releases.md); production facts are in [runbook.md](runbook.md).

The deployment uses app, frontend and document-parser images built from this repository. Releases update the existing WeKnora application; they do not introduce a second management console or a second knowledge database.

## Release identity

- Build app and frontend images from one clean, tested commit; build the parser image from the same commit when the release changes it.
- Tag images `local/octo-weknora-app:<branch>-<commit>-anydoc`, `local/octo-weknora-ui:<branch>-<commit>` and `local/octo-weknora-docreader:<branch>-<commit>`. The `-anydoc` suffix on the app image marks a build with the anydoc parser enabled. The exact tags in use are recorded in each release entry.
- The document parser (`docreader`) runs as its own service and image, built from `docker/Dockerfile.docreader`. A change under `docreader/` or to that Dockerfile, such as a parser dependency upgrade, reaches production only when the parser image is rebuilt from the new commit and the `docreader` container is replaced. Releases that do not touch those paths keep the running parser image.
- Use the upstream Dockerfiles; preserve the app's anydoc parser build rather than disabling it for a faster build.
- Inject the commit/version build arguments supported by the upstream app Dockerfile. Record image IDs and source commit in the private deployment evidence.
- Do not claim the old image was replaced merely by retagging it.

If an external dependency download blocks a full build, an overlay on a previously verified runtime image is an exception, not the default recipe. Use it when the reviewed source diff requires no new runtime dependency or asset. A narrowly reviewed additive SQL migration may also use this route only if the image copies the **complete migrations tree from the same source commit**, verifies the new migration file inside the image, runs it on a restored isolated database, and starts the old image against that upgraded database to prove image rollback compatibility. Recompile the release binary, build the matching UI, verify inherited parser/OS asset hashes and actual image IDs, and record the base image, build inputs, limits, restored-database and parser checks in private release evidence. A dependency, parser, OS-package or runtime-configuration change requires a complete compatible runtime build and corresponding regression checks before switching production. Do not describe a reviewed overlay as a full upstream Dockerfile build.

For a reused runtime image, compile the Go binary with the same module path that image contains. The gojieba dictionary path is embedded in the binary at build time: a binary compiled with GOMODCACHE=/go-modcache will panic if the runtime only contains the dictionary under /go/pkg/mod. Keep the reusable cache's physical files on the data volume while mounting it at the runtime-compatible path inside the build container, then verify the candidate starts before cutover.

## Replacement boundary

Update app and frontend image references in the existing deployment, and the parser image reference when it was rebuilt; recreate only the affected containers. Preserve existing volume mounts, network, secrets, embedding adapter, PostgreSQL and document parser settings unless a reviewed compatibility change requires otherwise. Do not use `docker compose down -v`.

There is no separate management console. The public Octo knowledge Bot is received by native WeKnora IM only. Other Bot/runtime services are separate and unchanged. The knowledge service does not read their configuration, credentials or workspaces.

## Persistent storage boundary

Keep application data, source snapshots, generated Git caches, parsing temporary files, build caches and private rollout evidence on a persistent data volume. The app's temporary directory must resolve inside its persistent application-data mount before a release is accepted.

Do not migrate a container runtime merely because a larger disk is available. Its target filesystem must support the runtime's overlay storage requirements. If it does not, keep the runtime on its verified filesystem, control root-disk growth with bounded logs and caches, and wait for a compatible replacement volume. Never reformat an active data volume as part of a release.

Check the target filesystem's overlay compatibility before changing containerd storage. Preserve the running and rollback images; investigate measured cache and log usage before any targeted cleanup. Avoid broad image or volume pruning during a release or source recovery.

Before a full image build, prefer at least 20 GiB free on the filesystem that actually holds containerd snapshots; stop the build if free space falls below 10 GiB. Stage source archives, Go/npm caches and temporary compilation on the data volume. After acceptance, retain the running images and one verified rollback pair, then remove only identified unused build cache and older image tags. Use `df` to verify physical recovery: Docker's logical “reclaimable” total is not the amount the root filesystem will necessarily gain.

When the existing data filesystem lacks the required OverlayFS features and no new block device is available, a preallocated ext4 loop image on that volume is a conditional migration option. An isolated OverlayFS mount probe only establishes kernel/filesystem compatibility. Before moving containerd, plan the image size, inner and outer capacity monitoring, an offline backup and rollback copy, complete consumer shutdown, fail-closed mount-before-containerd ordering, and container/image checks after restart and reboot. Never copy or remove containerd's live root during normal service operation.

## Required checks before switching

### Database rules around a migration

- The application's migration guard is not invoked by the standalone `migrate` CLI or when `AUTO_MIGRATE=false`. Those paths need the same preflight and post-migration checks before the application is started.
- Identify the target database by its schema and migration history, never by a migration number alone. Refuse dirty, unexpected or ambiguous schema states, and do not enable automatic dirty recovery without examining the partially applied migration.
- Make a consistent recovery point first and rehearse the migration on a restored isolated copy. Check objects, counts, extensions, indexes (including concurrently built ones), documents, vectors, the graph and the real business paths, and allow for locks and backfills during the maintenance window.
- Octo's down migrations can drop objects and data that existed before the upgrade, so they are not a general-purpose rollback. Restore a verified consistent recovery point instead. A previous application image on an upgraded schema is an option only for the paths actually tested: verify message-artifact access and account for writes made since the recovery point.
- `OCTO_PRESERVE_DELETING_KNOWLEDGE=true` keeps startup and housekeeping from rewriting existing deletion states. It does not stop queued delete tasks: verify the task backend and drain or stop deletion workers before enabling the app.
- `DISABLE_REGISTRATION=true` overrides the database registration mode for both public and invitation-based registration. Keep it set when registration must stay closed.
- The embedding adapter is a separately deployed dependency. Configure its upstream endpoint privately and verify real embeddings, retrieval and rollback compatibility in the candidate environment.
- When Neo4j is enabled, verify that its APOC version provides the procedures used by graph writes, reprocessing and deletion; an HTTP health response is insufficient.

1. Focused draft visibility tests plus upstream required checks complete successfully.
2. Compare deployed commit and release commit, including migrations and configuration defaults. Review existing local patches. Drain running source sync and parsing jobs, and check `pending/processing/finalizing` knowledge before replacing the app.
3. Create a consistent database backup and corresponding file snapshot; record the exact old images and Compose configuration privately. Record which stores and volumes the recovery point actually covers, including whether Milvus and Neo4j are included. A PostgreSQL dump plus application files is not a complete recovery point for stores it omits.
4. Test the release against an isolated restored database before its first deployment. Avoid connecting a second test application to the production database.
5. Build the images from the reviewed commit: app and frontend always, the parser image when this release changes it. Keep the original image IDs available.

## Acceptance after switching

- App/UI health and authenticated knowledge listing work.
- Existing documents, KB identities, model configuration and bindings remain available.
- One authorized Octo question returns evidence from the expected KB.
- An unpublished draft is absent from user search.
- A query outside the caller's scope is rejected.
- A representative document format still parses through the configured engine.
- 当发布涉及 Octo 群／子区控制面时，隔离恢复库的 API 验收必须覆盖直接查询、继承查询、仅维护授权，以及知识库仍被任一有效范围使用时网页删除返回 409。
- 生产管理界面必须从知识库反向核对最终使用范围；在宣布群管理能力完成前，还须由真实群主／群管理员完成一次本区提案、同人确认、绑定或解绑、撤销维护授权及后续问答。网页工作区管理员操作不能替代这一步。

Do not equate HTTP 200, a passing test suite or an isolated candidate with full integration acceptance. Record which native Bot flows, configuration operations, parsers and failure cases were actually exercised on the released revision. Keep untested combinations explicit in the [release entry](releases.md) and the [acceptance ledger](acceptance.md).

## Recovery

If no incompatible migration ran, restore the prior image references and verify readback. If migrations changed the schema incompatibly, an image rollback alone is insufficient: restore the reviewed database/file recovery point using the deployment runbook. Check the recovery point's exact store and volume coverage, and record any writes after it before restoring.

Private paths, credentials and deployment snapshots do not belong in this public repository.


---

## Building octo-weknora on the deployment network

The first successful release used these network-only overrides:

- Debian packages: Tsinghua mirror; APT signature verification unchanged.
- Go modules: goproxy.cn, with direct fallback and `sum.golang.org` verification.
- Rust toolchains and Cargo registry: rsproxy.cn; toolchain/crate integrity checks unchanged.

These are optional deployment-network choices, not changes to the host VPN or global proxy. Do not disable anydoc to work around a slow Rust download.

From a complete, clean Linux checkout with Docker Buildx. 源码从 Windows 检出里打包时，用 `git -c core.autocrlf=false -c core.eol=lf archive` 生成归档：默认的换行转换会把配置、迁移脚本和编译时内嵌的文本文件变成 CRLF，构建出的镜像与 Linux 检出的不一致。上传前确认归档里的这些文本文件没有回车符。

```sh
branch=<分支主题>            # 分支名去掉类型前缀：fix/octo-quoted-attachment 取 octo-quoted-attachment
revision=$(git rev-parse HEAD)
short=$(git rev-parse --short=9 HEAD)
python3 scripts/octo_build_recipe.py --output /tmp/octo-Dockerfile.app
docker build --network=host \
  --build-arg GOPROXY_ARG=https://goproxy.cn,direct \
  --build-arg GOSUMDB_ARG=sum.golang.org \
  --build-arg VERSION_ARG="$(tr -d '[:space:]' < VERSION)" \
  --build-arg COMMIT_ID_ARG="$revision" \
  -f /tmp/octo-Dockerfile.app -t "local/octo-weknora-app:${branch}-${short}-anydoc" .
docker build --build-arg VITE_FRONTEND_COMMIT="$revision" \
  -f frontend/Dockerfile -t "local/octo-weknora-ui:${branch}-${short}" frontend
```

`--network=host` applies only to build networking. Use it only where permitted; it does not publish application ports. On networks where upstream downloads are fast, the original Dockerfile remains available. `VERSION_ARG` 取自根目录的 `VERSION`。

Record both the application source commit and generated recipe SHA-256. A source commit alone does not capture network/build overrides or floating upstream tool versions. The generator expects its Rust environment anchor in both stages that install a toolchain (`browserskill` and `builder`) and fails when the upstream Dockerfile changes them, requiring review; `python3 scripts/test_octo_build_recipe.py` renders it against the current Dockerfile and runs in the `Docs check` job.

### 解析器镜像

文档解析服务（Compose 里的 `docreader`）是独立的 gRPC 服务，用自己的镜像，和 app 镜像里编译进去的 anydoc 解析器不是一回事。镜像从 `docker/Dockerfile.docreader` 构建，构建上下文是仓库根目录（Dockerfile 要复制 `packages/`、`docreader/` 和 `LICENSE`），用与 app、ui 相同的提交和命名：

```sh
docker build --network=host \
  --build-arg APT_MIRROR=<Debian 镜像源> \
  -f docker/Dockerfile.docreader \
  -t "local/octo-weknora-docreader:${branch}-${short}" .
```

`APT_MIRROR` 填的是 Debian 镜像源的根地址（不带 `debian` 路径），例如 `https://mirrors.tuna.tsinghua.edu.cn`。构建的两个阶段都要用 apt 装系统包，部署机在国内时不要省略：默认的 Debian 源只有几十 KB/s，换镜像源后整个构建约十分钟。基础镜像拉不下来时（镜像加速站偶发失败），先单独 `docker pull` 基础镜像再构建。构建时还要下载 uv 和 Python 依赖（PyPI）、protoc 和 grpc_health_probe（GitHub Releases；`packages/` 里放了对应该版本的 protoc 压缩包时改用本地包）以及 Playwright 的 WebKit（默认官方源，可用 `PLAYWRIGHT_DOWNLOAD_HOST` 或 `PLAYWRIGHT_WEBKIT_DOWNLOAD_HOST` 指到内部制品库）。基础镜像、Python 版本和依赖锁的对应关系见 [开发流程](../workflow/development.md#依赖安全更新)。

镜像里的解析器以非 root 用户（uid 10001）运行，只能写临时目录；浏览器装在 `/opt/ms-playwright`。旧版 Office 文件的转换在隔离下进行：转换程序拿不到服务的环境变量，也不能联网。隔离要求容器运行环境允许进程给自己加 seccomp 过滤；不允许时这一步会失败（解析器日志里有 `converter isolation`），不会退回无保护的转换，旧版 Office 文件解析失败，这时换回上一版解析器镜像。进入容器排查时默认就是这个普通用户，需要 root 的命令要显式加 `-u root`。

## 可选解析器缓存布局

`python scripts/octo_build_recipe.py --cache-parser --output /tmp/Dockerfile.octo` 将 Rust/Anydoc 构建放到完整应用源码与提交元数据之前，只依赖固定的解析器目录和构建脚本。后续业务修改可复用这部分 Docker 层，不关闭解析器，也不跳过网络校验。

结构检查已通过；当时发布仍使用先前验证的配方。首次采用这个新选项仍需验证完整镜像和解析功能，不能把结构检查当成实际缓存加速验收。

## Compose 编排模板

`deploy/octo/compose.yaml` 是一个自包含、全变量驱动的 Compose 模板，编排 Octo 实际使用的服务集：app、frontend（ui 镜像）、docreader、PostgreSQL（ParadeDB 镜像）、Redis 7、Milvus standalone（内嵌 etcd）、Neo4j（APOC Core 在首次启动时由官方镜像下载，需要容器能出网）和 Embedding 适配器（`deploy/octo/embedding-adapter.py` 以只读方式挂载进 Python 镜像，上游端点由 `OCTO_EMBEDDING_UPSTREAM` 指定）。变量插值自一个环境文件，样例在 `deploy/octo/compose.env.example`，变量名与上游 `.env.example` 保持一致。app、ui、docreader 的镜像名是变量，启动前必须先按上文方法构建并填入。模板只发布 frontend 的一个宿主机端口（`FRONTEND_PORT`），其余服务只在 Compose 网络内可达；文件存储固定为模板的 `app-data` 持久卷，不用对象存储。

模板不覆盖：沙箱虚拟机（`deploy/octo/sandbox-limit.py` 所在的独立 VM）、独立的 Nginx 入口容器（用户入口不是 frontend 容器，见 [运维手册](runbook.md)）、TLS 终止、数据源本地空间的私有挂载和任何真实取值。这个模板是按同一服务集新写的编排定义，不是现有生产环境配置的复制品。

启动前必须设置的变量：三个镜像 `OCTO_APP_IMAGE`、`OCTO_UI_IMAGE`、`OCTO_DOCREADER_IMAGE`；数据库 `DB_USER`、`DB_PASSWORD`、`DB_NAME`；`REDIS_PASSWORD`、`NEO4J_PASSWORD`；加密主密钥 `SYSTEM_AES_KEY`（恰好 32 字节；已存的密文靠它解密，丢失或更换后只能重新录入，例如模型密钥和 IM 渠道凭据）；Embedding 适配器上游 `OCTO_EMBEDDING_UPSTREAM`（HTTPS、不带凭据）。带 `:?` 校验的变量缺失时模板拒绝启动。

`AUTO_MIGRATE=false` 是模板的默认值，不要改掉：应用启动时的迁移守卫在 `AUTO_MIGRATE=false` 和独立工具两条路径上都不生效（见上文切换前检查），schema 只能由显式迁移应用，迁移前后按 [上线流程](release-procedure.md) 备份、预检并回读 `schema_migrations`。迁移用模板内的 `migrate` 一次性服务执行：app 镜像自带 golang-migrate 二进制和完整的 `migrations/versioned` 目录（`docker/Dockerfile.app` 构建时复制），DSN 构造与 `scripts/migrate.sh` 相同（密码 URL 编码、sslmode=disable）。全新安装先只启动 PostgreSQL、执行迁移、回读版本，再启动整套服务；升级时同样先跑 migrate，再替换 app 和 frontend 容器。

```sh
docker compose -f deploy/octo/compose.yaml --env-file <你的变量文件> up -d postgres
docker compose -f deploy/octo/compose.yaml --env-file <你的变量文件> --profile migrate run --rm migrate
docker compose -f deploy/octo/compose.yaml --env-file <你的变量文件> exec postgres \
  psql -U <DB_USER> -d <DB_NAME> -c "SELECT * FROM schema_migrations"
docker compose -f deploy/octo/compose.yaml --env-file <你的变量文件> up -d
```

Embedding 适配器只在 Compose 网络内监听（`embedding-adapter:8090`，`GET /health` 健康检查）：在模型配置里把 Embedding 模型的接口地址指向 `http://embedding-adapter:8090/v1`，凭据由适配器转发给上游。Neo4j 的 HTTP 健康检查不足以证明图谱可用，验收时核对 APOC 提供图谱写入用到的过程。

CI 用样例变量文件验证了三件事（Octo compose config 和 Octo compose smoke 两个检查）：模板能被 `docker compose config` 解析；PostgreSQL、Redis、Milvus、Neo4j 和 Embedding 适配器能拉起并达到健康；`migrations/versioned` 能在空库上用独立的 migrate 工具从零应用到最新版本。没有验证过的：从模板启动 app、frontend、docreader 这三个自建镜像，模板里的 `migrate` 一次性服务，真实 embedding 和文档解析。第一次用它建环境时，按 [上线流程](release-procedure.md) 的验收清单逐项验证并把结果记录进 [发布记录](releases.md)。

## 不属于 Octo 交付路径的部分

下面这些仍是上游 WeKnora 的交付配置，不用于 Octo 部署，不要把它们当成 Octo 的发布入口：

- `.github/workflows/docker-image.yml`：构建并把 `weknora-*` 镜像推到 Docker Hub，只在上游仓库运行。
- `helm/`：部署的是 `wechatopenai/weknora-*` 镜像，不含 Octo 的渠道和运营工作台。
- 根目录的 `docker-compose.yml` 和 `.env.example`：上游的服务编排和上游变量样例（`.env.example` 末尾附有 Octo 变量段），但根目录 Compose 不含 Embedding 适配器等 Octo 特有服务；Octo 的编排模板在 `deploy/octo/compose.yaml`。
- `Makefile` 的镜像目标（`DOCKER_IMAGE`）同样指向上游镜像名。
