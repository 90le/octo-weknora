# 构建与部署

> 本文是部署契约：发布身份、替换边界、存储边界、切换前检查和切换后验收。逐步操作见 [上线流程](release-procedure.md)，当前运行版本和验收证据见 [发布记录](releases.md)。

---

## octo-weknora deployment contract

This is the deployment contract, not a live release snapshot. The active revision, cutover result and acceptance evidence are maintained in [releases.md](releases.md); production facts are in [runbook.md](runbook.md).

The deployment uses app and frontend images built from this repository. Releases update the existing WeKnora application; they do not introduce a second management console or a second knowledge database.

## Release identity

- Build both images from one clean, tested commit.
- Tag images `local/octo-weknora-app:<branch>-<commit>-anydoc` and `local/octo-weknora-ui:<branch>-<commit>`. The `-anydoc` suffix on the app image marks a build with the anydoc parser enabled. The exact tags in use are recorded in each release entry.
- Use the upstream Dockerfiles; preserve the app's anydoc parser build rather than disabling it for a faster build.
- Inject the commit/version build arguments supported by the upstream app Dockerfile. Record image IDs and source commit in the private deployment evidence.
- Do not claim the old image was replaced merely by retagging it.

If an external dependency download blocks a full build, an overlay on a previously verified runtime image is an exception, not the default recipe. Use it when the reviewed source diff requires no new runtime dependency or asset. A narrowly reviewed additive SQL migration may also use this route only if the image copies the **complete migrations tree from the same source commit**, verifies the new migration file inside the image, runs it on a restored isolated database, and starts the old image against that upgraded database to prove image rollback compatibility. Recompile the release binary, build the matching UI, verify inherited parser/OS asset hashes and actual image IDs, and record the base image, build inputs, limits, restored-database and parser checks in private release evidence. A dependency, parser, OS-package or runtime-configuration change requires a complete compatible runtime build and corresponding regression checks before switching production. Do not describe a reviewed overlay as a full upstream Dockerfile build.

For a reused runtime image, compile the Go binary with the same module path that image contains. The gojieba dictionary path is embedded in the binary at build time: a binary compiled with GOMODCACHE=/go-modcache will panic if the runtime only contains the dictionary under /go/pkg/mod. Keep the reusable cache's physical files on the data volume while mounting it at the runtime-compatible path inside the build container, then verify the candidate starts before cutover.

## Replacement boundary

Update app and frontend image references in the existing deployment. Preserve existing volume mounts, network, secrets, embedding adapter, PostgreSQL and document parser settings unless a reviewed compatibility change requires otherwise. Do not use `docker compose down -v`.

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
5. Build both images from the reviewed commit. Keep the original image IDs available.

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

From a complete, clean Linux checkout with Docker Buildx:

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

Record both the application source commit and generated recipe SHA-256. A source commit alone does not capture network/build overrides or floating upstream tool versions. The generator fails if its expected Rust environment anchor changes, requiring review.

## 可选解析器缓存布局

`python scripts/octo_build_recipe.py --cache-parser --output /tmp/Dockerfile.octo` 将 Rust/Anydoc 构建放到完整应用源码与提交元数据之前，只依赖固定的解析器目录和构建脚本。后续业务修改可复用这部分 Docker 层，不关闭解析器，也不跳过网络校验。

结构检查已通过；当时发布仍使用先前验证的配方。首次采用这个新选项仍需验证完整镜像和解析功能，不能把结构检查当成实际缓存加速验收。

## 不属于 Octo 交付路径的部分

下面这些仍是上游 WeKnora 的交付配置，不用于 Octo 部署，不要把它们当成 Octo 的发布入口：

- `.github/workflows/docker-image.yml`：构建并把 `weknora-*` 镜像推到 Docker Hub，只在上游仓库运行。
- `helm/`：部署的是 `wechatopenai/weknora-*` 镜像，不含 Octo 的渠道和运营工作台。
- 根目录的 `docker-compose.yml` 和 `.env.example`：上游的服务编排和变量样例，不含 Octo 的变量。
- `Makefile` 的镜像目标（`DOCKER_IMAGE`）同样指向上游镜像名。
