#!/usr/bin/env python3
"""Tests for scripts/octo_build_recipe.py.

The app image is built on the deployment network from this recipe, and the
recipe refuses to render when the upstream Dockerfile moves its anchors. A
Dockerfile change that adds or removes a Rust stage has to fail here, on every
PR, instead of in the middle of a release: `python3 scripts/test_octo_build_recipe.py`.
"""

import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "octo_build_recipe.py"
spec = importlib.util.spec_from_file_location("octo_build_recipe", SCRIPT)
recipe = importlib.util.module_from_spec(spec)
spec.loader.exec_module(recipe)

DOCKERFILE = ROOT / "docker" / "Dockerfile.app"
ANCHOR = "ENV RUSTUP_HOME=/usr/local/rustup CARGO_HOME=/usr/local/cargo"
RUST_MIRRORS = "ENV RUSTUP_DIST_SERVER=https://rsproxy.cn RUSTUP_UPDATE_ROOT=https://rsproxy.cn/rustup"
CARGO_MIRROR = "RUN mkdir -p /usr/local/cargo && printf "
APT_MIRROR = "sed -i 's|http://deb.debian.org|http://mirrors.tuna.tsinghua.edu.cn|g' /etc/apt/sources.list.d/debian.sources && apt-get update"


def synthetic(anchors):
    return "FROM base\nRUN apt-get update\n" + (ANCHOR + "\nRUN true\n") * anchors


def split_stages(text):
    """(named stages by name, lines of the final unnamed stage)."""
    named, current, final = {}, None, []
    for line in text.splitlines():
        if line.startswith("FROM "):
            current = line.rsplit(" AS ", 1)[1].strip() if " AS " in line else None
            if current is not None:
                named[current] = []
                continue
        (named[current] if current is not None else final).append(line)
    return named, final


def assert_mirrored(case, lines):
    """Each Rust anchor is followed by the toolchain and crate mirrors, and
    every package update goes to the mirror first."""
    anchors = [i for i, line in enumerate(lines) if line == ANCHOR]
    updates = [line for line in lines if "apt-get update" in line]
    case.assertTrue(updates)
    for line in updates:
        case.assertIn(APT_MIRROR, line)
    for index in anchors:
        case.assertEqual(lines[index + 1], RUST_MIRRORS)
        case.assertTrue(lines[index + 2].startswith(CARGO_MIRROR))
    return len(anchors)


class Render(unittest.TestCase):
    def setUp(self):
        self.source = DOCKERFILE.read_text(encoding="utf-8")

    def test_both_rust_stages_get_the_mirrors(self):
        before, _ = split_stages(self.source)
        after, _ = split_stages(recipe.render(self.source))
        self.assertEqual(sorted(before), ["browserskill", "builder"])
        self.assertEqual(sorted(after), sorted(before))
        for name in ("browserskill", "builder"):
            self.assertEqual(assert_mirrored(self, after[name]), 1, name)
            # Only the mirror lines were added; the stage's own steps are intact.
            removed = [line for line in after[name] if line not in (RUST_MIRRORS,) and not line.startswith(CARGO_MIRROR)]
            self.assertEqual(
                [line.replace(APT_MIRROR, "apt-get update") for line in removed],
                before[name],
                name,
            )

    def test_runtime_stage_only_changes_the_package_source(self):
        before, _ = split_stages(self.source)
        after, final = split_stages(recipe.render(self.source))
        self.assertEqual(assert_mirrored(self, final), 0)
        self.assertNotIn(RUST_MIRRORS, final)
        self.assertEqual([line.replace(APT_MIRROR, "apt-get update") for line in final], split_stages(self.source)[1])
        self.assertEqual(after.keys(), before.keys())

    def test_no_package_update_is_left_on_the_default_source(self):
        rendered = recipe.render(self.source)
        self.assertEqual(rendered.count("apt-get update"), rendered.count(APT_MIRROR))

    def test_cache_parser_layout_keeps_the_parser_before_the_source_copy(self):
        rendered = recipe.render(self.source, cache_parser=True)
        self.assertEqual(rendered.count("COPY . .\n"), 1)
        order = [
            "COPY third_party/anydoc-go third_party/anydoc-go",
            "# Link the anydoc parser engine",
            "./scripts/build-anydoc-lib.sh",
            "COPY . .\n",
            "make build-prod",
        ]
        positions = [rendered.index(item) for item in order]
        self.assertEqual(positions, sorted(positions))


class Anchors(unittest.TestCase):
    def test_two_anchors_render(self):
        rendered = recipe.render(synthetic(2))
        self.assertEqual(rendered.count(RUST_MIRRORS), 2)
        self.assertEqual(rendered.count("apt-get update"), rendered.count(APT_MIRROR))

    def test_a_moved_or_missing_anchor_is_rejected(self):
        for anchors in (0, 1, 3):
            with self.subTest(anchors=anchors), self.assertRaises(ValueError):
                recipe.render(synthetic(anchors))


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    unittest.main()
