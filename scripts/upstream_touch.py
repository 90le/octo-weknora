#!/usr/bin/env python3
"""Report what an upstream change would touch in this fork.

Run this before porting anything from Tencent/WeKnora
(docs/workflow/upstream.md), on each candidate commit or on a range:

    python3 scripts/upstream_touch.py <commit> [<commit> ...]
    python3 scripts/upstream_touch.py v0.9.0..v0.9.1
    python3 scripts/upstream_touch.py v0.8.3..upstream/main    # how far upstream moved

Every path the change touches is classified against what this fork did to it
since the baseline tag (default v0.8.3):

  identity       pinned by scripts/check_octo_identity.py: keep Octo's side
  migration      numbering collides with Octo's: renumber
  workflow       CI configuration: keep the fork's guards and workflows
  fork-owned     root files that describe this fork: keep Octo's version
  octo-modified  an upstream file that Octo changed: expect conflicts
  octo-removed   a file Octo deleted: expect a modify/delete conflict
  octo-only      a path that exists only here: expect an add/add conflict
  untouched      Octo never changed it

Read-only. The upstream objects must be local (`git fetch upstream`); this
script fetches nothing.
"""
from __future__ import annotations

import argparse
import collections
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(Path(__file__).resolve().parent))
from check_octo_identity import pinned_paths  # noqa: E402

DEFAULT_BASELINE = "v0.8.3"
LIMIT = 15  # paths listed per class unless --all

CLASSES = [
    ("identity", "产品身份，保留 Octo 一侧"),
    ("migration", "迁移，重新编号到 Octo 的下一个号"),
    ("workflow", "CI 配置，保留 fork 的守卫和工作流"),
    ("fork-owned", "fork 的根文件，保留 Octo 的版本"),
    ("octo-modified", "Octo 改过的上游文件，预期有冲突"),
    ("octo-removed", "Octo 已删除的文件，预期是修改/删除冲突"),
    ("octo-only", "只在本仓库存在的路径，同名新增会冲突"),
    ("untouched", "Octo 没有改过"),
]

# Root files upstream also owns but that describe this fork now.
FORK_OWNED_ROOT_FILES = {
    "AGENTS.md", "CHANGELOG.md", "LICENSE", "README.md", "SECURITY.md", "THIRD_PARTY_NOTICES.md", "VERSION",
    ".env.example", ".gitattributes", ".gitignore", ".golangci.yml", "Makefile",
    "docker-compose.dev.yml", "docker-compose.yml", "go.mod", "go.sum",
}

MIGRATION_NUMBER = re.compile(r"^migrations/(?:versioned|sqlite|mysql)/(\d{6})_")


def git(*args, check=True):
    result = subprocess.run(["git", "-C", str(ROOT), *args], capture_output=True, text=True, encoding="utf-8")
    if check and result.returncode != 0:
        raise SystemExit(f"git {' '.join(args)} 失败：{result.stderr.strip()}")
    return result.stdout


def octo_delta(baseline):
    """path -> A (Octo added), M (Octo changed) or D (Octo deleted) since the baseline."""
    delta = {}
    for line in git("diff", "--name-status", "--no-renames", baseline, "HEAD").splitlines():
        if not line.strip():
            continue
        status, path = line.split("\t", 1)
        delta[path] = status[0]
    return delta


def classify(path, delta, pinned):
    if path in pinned:
        return "identity"
    if MIGRATION_NUMBER.match(path):
        return "migration"
    if path.startswith(".github/workflows/"):
        return "workflow"
    if path in FORK_OWNED_ROOT_FILES:
        return "fork-owned"
    status = delta.get(path)
    if status == "A":
        return "octo-only"
    if status == "M":
        return "octo-modified"
    if status == "D":
        return "octo-removed"
    return "untouched"


def resolve(revision):
    """Return (commit, date, subject) for a commit or range argument."""
    if ".." in revision:
        first, second = revision.split("..", 1)
        left = git("rev-parse", "--verify", "--quiet", first + "^{commit}", check=False).strip()
        right = git("rev-parse", "--verify", "--quiet", second + "^{commit}", check=False).strip()
        if not left or not right:
            raise SystemExit(f"找不到 {revision}。上游的对象要在本地：先 git fetch upstream")
        subject = git("log", "-1", "--format=%s", right).strip()
        date = git("log", "-1", "--format=%cs", right).strip()
        return f"{left[:9]}..{right[:9]}", date, subject
    commit = git("rev-parse", "--verify", "--quiet", revision + "^{commit}", check=False).strip()
    if not commit:
        raise SystemExit(f"找不到 {revision}。上游的对象要在本地：先 git fetch upstream")
    subject = git("log", "-1", "--format=%s", commit).strip()
    date = git("log", "-1", "--format=%cs", commit).strip()
    return commit[:9], date, subject


def changed_paths(revision):
    if ".." in revision:
        first, second = revision.split("..", 1)
        return [line for line in git("diff", "--name-only", "--no-renames", first, second).splitlines() if line]
    out = git("diff-tree", "-r", "--no-commit-id", "--name-only", "--no-renames", "--first-parent", "-m", revision)
    return [line for line in out.splitlines() if line]


def main():
    parser = argparse.ArgumentParser(description="上游改动会碰到 Octo 的哪些文件。只读，不拉取任何东西。")
    parser.add_argument("revisions", nargs="+", help="提交、分支、标签，或 A..B 范围")
    parser.add_argument("--baseline", default=DEFAULT_BASELINE, help=f"上游基线标签（默认 {DEFAULT_BASELINE}）")
    parser.add_argument("--all", action="store_true", help="列出每一个路径，默认每类只列前 %d 个" % LIMIT)
    parser.add_argument("--quiet", action="store_true", help="每个修订只打印分类计数")
    args = parser.parse_args()

    if not git("rev-parse", "--verify", "--quiet", args.baseline + "^{commit}", check=False).strip():
        raise SystemExit(f"找不到基线 {args.baseline}")
    delta = octo_delta(args.baseline)
    pinned = pinned_paths(group="identity")
    octo_changed = sum(1 for status in delta.values() if status in "AM")

    for revision in args.revisions:
        short, date, subject = resolve(revision)
        paths = changed_paths(revision)
        groups = collections.defaultdict(list)
        for path in paths:
            groups[classify(path, delta, pinned)].append(path)
        print(f"== {short}  {date}  {subject[:90]}")
        print(f"   {len(paths)} 个路径；Octo 自 {args.baseline} 起新增或改过 {octo_changed} 个路径")
        for name, hint in CLASSES:
            members = groups.get(name, [])
            if not members:
                continue
            print(f"   {name:14} {len(members):5}   {hint}")
            if name == "untouched" or args.quiet:
                continue
            shown = members if args.all else members[:LIMIT]
            for path in shown:
                number = MIGRATION_NUMBER.match(path)
                suffix = f"   (上游编号 {number.group(1)})" if number else ""
                print(f"       {path}{suffix}")
            if len(members) > len(shown):
                print(f"       … 还有 {len(members) - len(shown)} 个，加 --all 查看")
        print("   下一步见 docs/workflow/upstream.md")
    return 0


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    sys.exit(main())
