#!/usr/bin/env python3
"""Check the Octo documentation set.

Five read-only checks, run by CI and before committing doc changes
(`python3 scripts/check_docs.py`, works from any directory):

  links     relative links in the Octo docs resolve, and their anchors exist
  versions  the files that docs/workflow/development.md says must stay in sync
            all carry the same version as the root VERSION
  secrets   no credential-like strings or private IP literals in the Octo docs
  facts     numbers the docs quote from code still match the code
  layout    tracked files sit where AGENTS.md says they may: nothing from a
            local-only directory, nothing forced in past .gitignore, no new
            top-level entry, and every Markdown file registered

The exit status is non-zero when any check fails.
"""
from __future__ import annotations

import fnmatch
import json
import os
import re
import subprocess
import sys
import urllib.parse
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

# The Octo documentation set. Frozen files under docs/history/ are not checked
# (only the directory's README): their links were re-pointed once and they are
# never edited again. website-docs/ and the other upstream sub-projects keep
# their own docs and tooling.
DOC_FILES = [
    "AGENTS.md",
    "README.md",
    "CHANGELOG.md",
    "SECURITY.md",
    "cli/AGENTS.md",
    "cli/README.md",
    "docs/README.md",
    "docs/LITE.md",
    "docs/history/README.md",
]
DOC_GLOBS = [
    "docs/product/*.md",
    "docs/ops/*.md",
    "docs/workflow/*.md",
    "deploy/octo/*.md",
    "internal/im/octo/*.md",
    "patches/octo/*.md",
    "tests/octo-agent-eval/*.md",
    ".agents/skills/*/SKILL.md",
]

# Where tracked files may live. AGENTS.md ("文件放在哪里") states the rules;
# these lists make them stick, because this script runs before every commit and
# as a required check on every PR. Adding to a list is a deliberate act: do it
# in the same commit and say why.

# Directories that hold work from one machine. .gitignore excludes them, so a
# tracked path inside one was forced in.
LOCAL_ONLY_DIRS = (".scratch", "graphify-out", "本地运维资料")

# Tracked files that match a .gitignore rule for reasons that predate these
# checks. Any other tracked file matching an ignore rule is rejected.
TRACKED_DESPITE_IGNORE = {
    "docreader/.pylintrc",
    "helm/.helmignore",
    "packages/.gitkeep",
}

# The top level is closed.
ROOT_FILES = {
    ".air.toml",
    ".dockerignore",
    ".env.example",
    ".env.lite.example",
    ".gitattributes",
    ".gitignore",
    ".golangci.yml",
    "AGENTS.md",
    "CHANGELOG.md",
    "LICENSE",
    "Makefile",
    "README.md",
    "SECURITY.md",
    "THIRD_PARTY_NOTICES.md",
    "VERSION",
    "docker-compose.dev.yml",
    "docker-compose.yml",
    "go.mod",
    "go.sum",
    "rerank_server_demo.py",
    "test_agent_config.sh",
}
ROOT_DIRS = {
    ".agents",
    ".github",
    "Formula",
    "cli",
    "client",
    "cmd",
    "config",
    "dataset",
    "deploy",
    "docker",
    "docreader",
    "docs",
    "examples",
    "frontend",
    "helm",
    "internal",
    "licenses",
    "mcp-server",
    "migrations",
    "miniprogram",
    "misc",
    "packages",
    "patches",
    "scripts",
    "skills",
    "testdata",
    "tests",
    "third_party",
    "website-docs",
}

# docs/history/ is frozen: nothing is added and nothing is checked there.
HISTORY_FILES = {
    "docs/history/CHANGELOG-upstream.md",
    "docs/history/OCTO-PLAN.md",
    "docs/history/OCTO-STATUS.md",
    "docs/history/README.md",
    "docs/history/prototypes/knowledge-ops-v2.html",
    "docs/history/release-v0.8.3-audit.md",
}

# Files under docs/ that are not documentation pages: the generated API
# reference and the images that pages embed.
DOC_RESOURCE_FILES = {
    "docs/docs.go",
    "docs/swagger.json",
    "docs/swagger.yaml",
    "docs/swagger_contract_test.go",
}
DOC_RESOURCE_PREFIXES = ("docs/images/",)
DOC_ASSET_SUFFIXES = (".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp")

DOC_PAGE = re.compile(r"(product|ops|workflow)/([^/]+)\.md$")

# Markdown outside the Octo documentation set that ships with the code. It is
# left unchecked and is not a place to add to: new documentation goes under
# docs/ and is registered in DOC_FILES or DOC_GLOBS. website-docs/ and test
# fixtures are exempt and not listed.
UPSTREAM_MARKDOWN = {
    ".github/pull_request_template.md",
    "cli/CHANGELOG.md",
    "cli/skills/weknora-rag-search/SKILL.md",
    "cli/skills/weknora-rag-search/references/chat.md",
    "cli/skills/weknora-rag-search/references/search-chunks.md",
    "cli/skills/weknora-shared/SKILL.md",
    "client/README.md",
    "client/README_EN.md",
    "cmd/milvus-migrate/README.md",
    "dataset/README_zh.md",
    "docreader/README.md",
    "docreader/THIRD_PARTY_NOTICES.md",
    "examples/mcp-demo/README.md",
    "examples/skills/README.md",
    "examples/skills/pdf-processing/FORMS.md",
    "examples/skills/pdf-processing/SKILL.md",
    "frontend/tests/source-locate/README.md",
    "helm/README.md",
    "internal/application/access/README.md",
    "internal/application/attachment/README.md",
    "internal/datasource/CONNECTOR_IMPLEMENTATION_GUIDE.md",
    "internal/datasource/README.md",
    "internal/datasource/connector/github/README.md",
    "internal/event/SUMMARY.md",
    "internal/event/usage_example.md",
    "internal/modelcontext/README.md",
    "internal/textconv/data/README.md",
    "mcp-server/CHANGELOG.md",
    "mcp-server/EXAMPLES.md",
    "mcp-server/INSTALL.md",
    "mcp-server/MCP_CONFIG.md",
    "mcp-server/PROJECT_SUMMARY.md",
    "mcp-server/README.md",
    "migrations/mysql/README.md",
    "miniprogram/README.md",
    "misc/intro-video/README.md",
    "packages/dsh-weknora/README.md",
    "packages/dsh-weknora/README_CN.md",
    "scripts/browserskill.md",
    "scripts/cloud-image/README.md",
    "skills/executive-pptx/SKILL.md",
    "third_party/anydoc-go/README.md",
    "third_party/anydoc-go/UPGRADE-0.2.4.md",
}

# development.md §7: the root VERSION is the single source of truth.
def _read_version_file(path: Path) -> str:
    return path.read_text(encoding="utf-8").strip()


def _read_package_version(path: Path) -> str:
    return json.loads(path.read_text(encoding="utf-8"))["version"]


def _read_chart_version(path: Path) -> dict:
    text = path.read_text(encoding="utf-8")
    return {
        "appVersion": re.search(r"^appVersion:\s*[\"']?([^\"'\s]+)", text, re.M).group(1),
        "version": re.search(r"^version:\s*[\"']?([^\"'\s]+)", text, re.M).group(1),
    }


VERSION_SOURCES = {
    "VERSION": _read_version_file,
    "website-docs/VERSION": _read_version_file,
    "frontend/package.json": _read_package_version,
    "website-docs/package.json": _read_package_version,
    "helm/Chart.yaml": _read_chart_version,
}

# The repository is public. These are tripwires for the worst cases, not a
# substitute for review: topology identifiers such as the production host name
# are allowed only in docs/ops/runbook.md and are not looked for here.
SECRET_PATTERNS = [
    ("私钥内容", re.compile(r"-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----")),
    (
        "已知令牌前缀",
        re.compile(r"\b(?:sk-[A-Za-z0-9]{20,}|ghp_[A-Za-z0-9]{30,}|AKID[A-Za-z0-9]{20,})\b"),
    ),
    (
        "凭据赋值",
        re.compile(
            r"(?i)\b(?:password|passwd|secret|token|api[_-]?key|bearer)\s*[:=]\s*['\"]?"
            r"[A-Za-z0-9_./+=-]{12,}"
        ),
    ),
    (
        "内网 IP",
        re.compile(
            r"(?<![\d.])(?:10\.\d{1,3}\.\d{1,3}\.\d{1,3}"
            r"|172\.(?:1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3}"
            r"|192\.168\.\d{1,3}\.\d{1,3}"
            r"|100\.(?:6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.\d{1,3}\.\d{1,3})(?![\d.])"
        ),
    ),
]


class Fact:
    """A number the docs quote from code: (code file, regex) -> (doc file, text)."""

    def __init__(self, name, code, pattern, convert, doc, expect):
        self.name = name
        self.code = ROOT / code
        self.pattern = re.compile(pattern, re.M)
        self.convert = convert
        self.doc = ROOT / doc
        self.expect = expect


FACTS = [
    Fact(
        "IM 沙箱 CPU 上限",
        "internal/sandbox/im_policy.go",
        r"IMMaxCPU\s*=\s*([\d.]+)",
        lambda m: str(int(float(m))),
        "docs/product/im-sandbox.md",
        lambda n: f"CPU {n} 核",
    ),
    Fact(
        "IM 沙箱内存上限",
        "internal/sandbox/im_policy.go",
        r"IMMaxMemoryBytes\s+int64\s*=\s*(\d+)\s*\*\s*1024\s*\*\s*1024\s*\*\s*1024",
        lambda m: m,
        "docs/product/im-sandbox.md",
        lambda n: f"内存 {n} GiB",
    ),
    Fact(
        "IM 沙箱 PIDs 上限",
        "internal/sandbox/im_policy.go",
        r"IMMaxPIDs\s+int64\s*=\s*(\d+)",
        lambda m: m,
        "docs/product/im-sandbox.md",
        lambda n: f"PIDs {n}",
    ),
    Fact(
        "/workspace tmpfs 大小",
        "internal/sandbox/im_docker_budget.go",
        r'imWorkspaceTmpfs\s*=\s*"[^"]*?size=(\d+)',
        lambda m: str(int(m) // (1024 * 1024)),
        "docs/product/im-sandbox.md",
        lambda n: f"{n} MiB `/workspace`",
    ),
    Fact(
        "/tmp tmpfs 大小",
        "internal/sandbox/im_docker_budget.go",
        r'imTmpTmpfs\s*=\s*"[^"]*?size=(\d+)',
        lambda m: str(int(m) // (1024 * 1024)),
        "docs/product/im-sandbox.md",
        lambda n: f"{n} MiB `/tmp`",
    ),
    Fact(
        "沙箱同时运行的容器数",
        "deploy/octo/sandbox-limit.py",
        r"^LIMIT\s*=\s*(\d+)",
        lambda m: m,
        "docs/ops/maintenance.md",
        lambda n: f"最多 {n} 个容器",
    ),
    Fact(
        "Embedding 适配器监听端口",
        "deploy/octo/embedding-adapter.py",
        r"ThreadingHTTPServer\(\('0\.0\.0\.0',\s*(\d+)\)",
        lambda m: m,
        "docs/ops/runbook.md",
        lambda n: f"`:{n}`",
    ),
    Fact(
        "SQLite 迁移版本常量",
        "internal/database/migration_sqlite_versioned_schema_test.go",
        r"expectedSQLiteMigrationVersion\s*=\s*(\d+)",
        lambda m: m,
        "docs/ops/runbook.md",
        lambda n: f"当前是 {n}",
    ),
    # The drain queries in release-procedure.md name tables and states; keep
    # them tied to the code that defines those states.
    Fact(
        "消息收件表",
        "migrations/versioned/000124_octo_message_inbox.up.sql",
        r"CREATE TABLE IF NOT EXISTS (\w+)",
        lambda m: m,
        "docs/ops/release-procedure.md",
        lambda n: f"FROM {n}",
    ),
    Fact(
        "消息收件的未完成状态",
        "internal/im/octo/inbox.go",
        r"(\[\]string\{\"queued\", \"processing\", \"reply_pending\"\})",
        lambda m: ", ".join(f"'{name}'" for name in re.findall(r"\"(\w+)\"", m)),
        "docs/ops/release-procedure.md",
        lambda n: f"IN ({n})",
    ),
    Fact(
        "数据源同步的运行中状态",
        "internal/types/datasource.go",
        r'SyncLogStatusRunning\s*=\s*"(\w+)"',
        lambda m: m,
        "docs/ops/release-procedure.md",
        lambda n: f"sync_logs WHERE status = '{n}'",
    ),
    Fact(
        "GitHub 文档同步的运行中状态",
        "internal/types/github_document_sync.go",
        r'GitHubDocumentRunRunning\s*=\s*"(\w+)"',
        lambda m: m,
        "docs/ops/release-procedure.md",
        lambda n: f"github_document_sync_runs WHERE status = '{n}'",
    ),
    Fact(
        "知识解析状态：排队",
        "internal/types/knowledge.go",
        r'ParseStatusPending\s*=\s*"(\w+)"',
        lambda m: m,
        "docs/ops/release-procedure.md",
        lambda n: f"'{n}'",
    ),
    Fact(
        "知识解析状态：处理中",
        "internal/types/knowledge.go",
        r'ParseStatusProcessing\s*=\s*"(\w+)"',
        lambda m: m,
        "docs/ops/release-procedure.md",
        lambda n: f"'{n}'",
    ),
    Fact(
        "知识解析状态：收尾中",
        "internal/types/knowledge.go",
        r'ParseStatusFinalizing\s*=\s*"(\w+)"',
        lambda m: m,
        "docs/ops/release-procedure.md",
        lambda n: f"'{n}'",
    ),
]

MIGRATION_FILE = re.compile(r"\b\d{6}_[A-Za-z0-9_]+\.(?:up|down)\.sql\b")


class Findings:
    def __init__(self):
        self.items = []

    def add(self, check, path, line, message):
        location = path.relative_to(ROOT).as_posix() if path else "-"
        self.items.append((check, location, line, message))

    def extend_check(self, check):
        return [item for item in self.items if item[0] == check]


def read_text(path: Path):
    # newline="" keeps line breaks intact so line numbers stay stable.
    with open(path, "r", encoding="utf-8", newline="") as handle:
        return handle.read()


def doc_files():
    files = [ROOT / name for name in DOC_FILES]
    for pattern in DOC_GLOBS:
        files.extend(sorted(p for p in ROOT.glob(pattern) if p.is_file()))
    return files


def prose_lines(text):
    """Yield (line number, line) for lines outside ``` and ~~~ fences."""
    fence = None
    for number, line in enumerate(text.split("\n"), 1):
        marker = re.match(r"^\s{0,3}(`{3,}|~{3,})", line)
        if marker:
            char = marker.group(1)[0]
            fence = char if fence is None else (None if fence == char else fence)
            continue
        if fence is None:
            yield number, line


def slugify(heading):
    """GitHub-style heading anchor."""
    heading = re.sub(r"`([^`]*)`", r"\1", heading)
    heading = re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", heading)
    heading = re.sub(r"<[^>]+>", "", heading)
    heading = heading.strip().lower()
    heading = re.sub(r"[^\w\- ]", "", heading)
    return heading.replace(" ", "-")


def loose(anchor):
    return re.sub(r"[^0-9a-z\w]", "", anchor.lower())


_anchor_cache = {}


def anchors(path: Path):
    if path in _anchor_cache:
        return _anchor_cache[path]
    found = set()
    if path.is_file() and path.suffix.lower() == ".md":
        seen = {}
        for _, line in prose_lines(read_text(path)):
            match = re.match(r"^ {0,3}#{1,6}\s+(.*?)\s*#*\s*$", line)
            if match:
                base = slugify(match.group(1))
                count = seen.get(base, 0)
                seen[base] = count + 1
                found.add(base if count == 0 else f"{base}-{count}")
            found.update(re.findall(r"<a\s+(?:id|name)=[\"']([^\"']+)[\"']", line))
    _anchor_cache[path] = found
    return found


LINK = re.compile(r"!?\[(?:[^\]\\]|\\.)*\]\(\s*<?([^\s)>]+)>?(?:\s+[^)]*?)?\s*\)")
HTML_LINK = re.compile(r"\b(?:src|href)\s*=\s*[\"']([^\"']+)[\"']")
REFERENCE = re.compile(r"^ {0,3}\[[^\]]+\]:\s*<?(\S+?)>?(?:\s|$)")
EXTERNAL = re.compile(r"^(?:[a-z][a-z0-9+.-]*:|//)", re.IGNORECASE)
PLACEHOLDER = re.compile(r"[<>{}|\s]")


def check_links(files, findings):
    for path in files:
        for number, line in prose_lines(read_text(path)):
            targets = [m.group(1) for m in LINK.finditer(line)]
            targets += [m.group(1) for m in HTML_LINK.finditer(line)]
            reference = REFERENCE.match(line)
            if reference:
                targets.append(reference.group(1))
            for target in targets:
                target = target.strip()
                if not target or EXTERNAL.match(target) or PLACEHOLDER.search(target):
                    continue
                location, _, fragment = target.partition("#")
                location = urllib.parse.unquote(location.split("?")[0])
                fragment = urllib.parse.unquote(fragment)
                if not location:
                    resolved = path
                else:
                    resolved = (ROOT / location[1:]) if location.startswith("/") else (path.parent / location)
                    resolved = Path(resolved).resolve()
                    if not resolved.exists():
                        findings.add("links", path, number, f"链接目标不存在：{target}")
                        continue
                if fragment and resolved.suffix.lower() == ".md":
                    known = anchors(resolved)
                    if fragment not in known and loose(fragment) not in {loose(a) for a in known}:
                        findings.add("links", path, number, f"锚点不存在：{target}")


def check_versions(findings):
    try:
        expected = _read_version_file(ROOT / "VERSION")
    except (OSError, ValueError) as error:
        findings.add("versions", ROOT / "VERSION", 0, f"无法读取版本号：{error}")
        return
    for name, loader in VERSION_SOURCES.items():
        path = ROOT / name
        try:
            value = loader(path)
        except (OSError, ValueError, KeyError, AttributeError) as error:
            findings.add("versions", path, 0, f"无法解析版本号：{error}")
            continue
        values = value if isinstance(value, dict) else {"version": value}
        for key, actual in values.items():
            if actual.lstrip("v") != expected.lstrip("v"):
                findings.add(
                    "versions",
                    path,
                    0,
                    f"{key} 是 {actual}，根 VERSION 是 {expected}；两处必须一致",
                )


def check_secrets(files, findings):
    for path in files:
        for number, line in enumerate(read_text(path).split("\n"), 1):
            for label, pattern in SECRET_PATTERNS:
                if pattern.search(line):
                    findings.add("secrets", path, number, f"疑似{label}，请移出已跟踪文档")

def check_facts(files, findings):
    for fact in FACTS:
        try:
            text = read_text(fact.code)
        except OSError as error:
            findings.add("facts", fact.code, 0, f"{fact.name}：无法读取代码文件（{error}）")
            continue
        match = fact.pattern.search(text)
        if not match:
            findings.add("facts", fact.code, 0, f"{fact.name}：代码里找不到匹配的模式，请更新 scripts/check_docs.py")
            continue
        expected = fact.expect(fact.convert(match.group(1)))
        try:
            doc_text = read_text(fact.doc)
        except OSError as error:
            findings.add("facts", fact.doc, 0, f"{fact.name}：无法读取文档（{error}）")
            continue
        if expected not in doc_text:
            findings.add(
                "facts",
                fact.doc,
                0,
                f"{fact.name}：代码是“{expected}”，文档里没有找到；改了代码要同步改文档",
            )

    known = {p.name for p in (ROOT / "migrations").glob("**/*") if p.is_file()}
    for path in files:
        for number, line in prose_lines(read_text(path)):
            for name in MIGRATION_FILE.findall(line):
                if name not in known:
                    findings.add("facts", path, number, f"引用的迁移文件不存在：{name}")


def tracked_paths(*options):
    """Paths in the index, read without taking the index lock (the pre-commit
    hook runs this script while git itself holds that lock)."""
    env = dict(os.environ, GIT_OPTIONAL_LOCKS="0")
    result = subprocess.run(
        ["git", "-C", str(ROOT), "ls-files", "-z", *options], capture_output=True, env=env
    )
    if result.returncode != 0:
        raise RuntimeError(result.stderr.decode("utf-8", "replace").strip() or "git ls-files 失败")
    return [p.decode("utf-8") for p in result.stdout.split(b"\0") if p]


def is_fixture(path):
    return path.startswith("testdata/") or "/testdata/" in path or "/fixtures/" in path


def is_registered_doc(path):
    return path in DOC_FILES or any(fnmatch.fnmatchcase(path, pattern) for pattern in DOC_GLOBS)


def is_doc_asset(path):
    return path.startswith(DOC_RESOURCE_PREFIXES) and path.lower().endswith(DOC_ASSET_SUFFIXES)


def check_layout(tracked, ignored, index_text, findings):
    """`tracked` is what git tracks, `ignored` the subset that matches a
    .gitignore rule, `index_text` the content of docs/README.md."""
    top_level = set()
    for path in tracked:
        top_level.add(path.split("/")[0])
        if path.split("/")[0] in LOCAL_ONLY_DIRS:
            findings.add("layout", ROOT / path, 0, "本机专有目录里的文件不能入库")
        elif path in ignored and path not in TRACKED_DESPITE_IGNORE:
            findings.add("layout", ROOT / path, 0, "被 .gitignore 忽略的文件被强行加入")
        elif path.startswith("docs/"):
            check_docs_tree(path, index_text, findings)
        elif path.lower().endswith(".md") and "/" in path:
            if not (
                path.startswith("website-docs/")
                or is_fixture(path)
                or is_registered_doc(path)
                or path in UPSTREAM_MARKDOWN
            ):
                findings.add(
                    "layout",
                    ROOT / path,
                    0,
                    "未登记的 Markdown 文件；说明只写进已有文档，临时的内容放 .scratch/",
                )
    for entry in sorted(top_level - ROOT_DIRS - ROOT_FILES):
        findings.add("layout", ROOT / entry, 0, "顶层多出未登记的条目；确需新增时在 scripts/check_docs.py 登记")
    for entry in sorted((ROOT_DIRS | ROOT_FILES) - top_level):
        findings.add("layout", ROOT / entry, 0, "顶层条目被删除，但没有更新 scripts/check_docs.py 的清单")


def check_docs_tree(path, index_text, findings):
    rest = path[len("docs/") :]
    page = DOC_PAGE.search(rest)
    if rest == "README.md" or path in DOC_FILES or path in HISTORY_FILES:
        return
    if page and f"({page.group(1)}/{page.group(2)}.md" in index_text:
        return
    if path in DOC_RESOURCE_FILES or is_doc_asset(path):
        return
    if rest.startswith("history/"):
        findings.add("layout", ROOT / path, 0, "docs/history/ 已冻结，不能新增文件")
    elif page:
        findings.add("layout", ROOT / path, 0, "新文档没有登记到 docs/README.md 的索引")
    else:
        findings.add("layout", ROOT / path, 0, "docs/ 里未登记的文件；新增文档先在已有文档里加小节")


def main():
    findings = Findings()
    files = doc_files()
    missing = [str(p.relative_to(ROOT)) for p in files if not p.is_file()]
    for name in missing:
        findings.add("links", ROOT / name, 0, "文档清单里的文件不存在")
    present = [p for p in files if p.is_file()]
    check_links(present, findings)
    check_versions(findings)
    check_secrets(present, findings)
    check_facts(present, findings)
    try:
        check_layout(
            tracked_paths(),
            set(tracked_paths("-i", "-c", "--exclude-per-directory=.gitignore")),
            read_text(ROOT / "docs/README.md"),
            findings,
        )
    except (OSError, RuntimeError) as error:
        findings.add("layout", None, 0, f"无法检查文件布局：{error}")

    for check in ("links", "versions", "secrets", "facts", "layout"):
        items = findings.extend_check(check)
        print(f"{check}: {'ok' if not items else str(len(items)) + ' problem(s)'}")
        for _, location, line, message in items:
            where = f"{location}:{line}" if line else location
            print(f"  {where}: {message}")
    total = len(findings.items)
    print(f"docs checked: {len(present)}; problems: {total}")
    return 1 if total else 0


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    sys.exit(main())
