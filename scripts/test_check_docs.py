#!/usr/bin/env python3
"""Tests for the layout check in scripts/check_docs.py.

The layout check is what stops a stray note or a file from .scratch/ from
being committed, so it gets its own tests: `python3 scripts/test_check_docs.py`.
"""

import importlib.util
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "check_docs.py"
spec = importlib.util.spec_from_file_location("check_docs", SCRIPT)
check_docs = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check_docs)

INDEX = check_docs.read_text(check_docs.ROOT / "docs" / "README.md")


def layout(tracked, ignored=()):
    findings = check_docs.Findings()
    check_docs.check_layout(tracked, set(ignored), INDEX, findings)
    return sorted((location, message) for _, location, _, message in findings.items)


def real_tracked():
    return check_docs.tracked_paths()


class Layout(unittest.TestCase):
    def test_repository_passes(self):
        self.assertEqual(layout(real_tracked()), [])

    def test_local_only_directory_is_rejected(self):
        for directory in check_docs.LOCAL_ONLY_DIRS:
            problems = layout(real_tracked() + [f"{directory}/notes.md"])
            self.assertIn((f"{directory}/notes.md", "本机专有目录里的文件不能入库"), problems)

    def test_file_ignored_by_gitignore_is_rejected(self):
        tracked = real_tracked()
        self.assertIn(
            ("internal/trace.log", "被 .gitignore 忽略的文件被强行加入"),
            layout(tracked + ["internal/trace.log"], ignored={"internal/trace.log"}),
        )
        # The upstream files that were tracked before the rules existed stay allowed.
        self.assertEqual(layout(tracked, ignored=set(check_docs.TRACKED_DESPITE_IGNORE)), [])

    def test_new_top_level_entry_is_rejected_and_a_removed_one_is_noticed(self):
        tracked = real_tracked()
        added = "顶层多出未登记的条目；确需新增时在 scripts/check_docs.py 登记"
        self.assertIn(("NOTES.md", added), layout(tracked + ["NOTES.md"]))
        self.assertIn(("reports", added), layout(tracked + ["reports/overview.md"]))
        removed = [p for p in tracked if not p.startswith("helm/")]
        self.assertTrue(any(location == "helm" and "被删除" in message for location, message in layout(removed)))

    def test_unregistered_markdown_is_rejected(self):
        tracked = real_tracked()
        stray = "未登记的 Markdown 文件；说明只写进已有文档，临时的内容放 .scratch/"
        for path in ["internal/event/HANDOFF.md", "cli/notes/plan.md"]:
            self.assertIn((path, stray), layout(tracked + [path]))
        for path in [
            "internal/im/octo/CAPABILITIES.md",
            ".agents/skills/octo-release/SKILL.md",
            "docreader/README.md",
            "docreader/testdata/test.md",
            "website-docs/99-new/page.md",
        ]:
            self.assertEqual(layout(tracked + [path]), [], path)

    def test_docs_tree(self):
        tracked = real_tracked()
        self.assertIn(
            ("docs/product/new-page.md", "新文档没有登记到 docs/README.md 的索引"),
            layout(tracked + ["docs/product/new-page.md"]),
        )
        self.assertIn(
            ("docs/history/2026-01-01-session.md", "docs/history/ 已冻结，不能新增文件"),
            layout(tracked + ["docs/history/2026-01-01-session.md"]),
        )
        unregistered = "docs/ 里未登记的文件；新增文档先在已有文档里加小节"
        self.assertIn(("docs/AI_HANDOFF.md", unregistered), layout(tracked + ["docs/AI_HANDOFF.md"]))
        # docs/images/ is for pictures that pages embed, not a place for notes.
        self.assertIn(("docs/images/notes.md", unregistered), layout(tracked + ["docs/images/notes.md"]))
        self.assertEqual(layout(tracked + ["docs/images/new-diagram.png"]), [])


class TrackedPaths(unittest.TestCase):
    def test_reads_the_index_of_a_repository(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            env = dict(os.environ, GIT_CONFIG_GLOBAL=str(root / "no-global-config"))
            env.pop("GIT_CONFIG_SYSTEM", None)

            def git(*args):
                return subprocess.run(
                    ["git", "-C", str(root), *args], capture_output=True, env=env, check=True
                )

            git("init", "-q")
            (root / ".gitignore").write_text("ignored.txt\n", encoding="utf-8")
            for name in ("ignored.txt", "kept.txt"):
                (root / name).write_text("", encoding="utf-8")
            git("add", "-f", "ignored.txt")
            git("add", "kept.txt")
            original_root, check_docs.ROOT = check_docs.ROOT, root
            try:
                self.assertEqual(check_docs.tracked_paths(), ["ignored.txt", "kept.txt"])
                self.assertEqual(
                    check_docs.tracked_paths("-i", "-c", "--exclude-per-directory=.gitignore"),
                    ["ignored.txt"],
                )
            finally:
                check_docs.ROOT = original_root


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    unittest.main()
