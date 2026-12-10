#!/usr/bin/env python3
"""Report how far this fork is from upstream, reproducibly.

The number this prints is not a target to drive to zero — upstream keeps
moving. It answers one question: which upstream commits have no counterpart
here, so a reader can decide what is worth taking. Run it before starting a
porting batch and again after merging one; the difference is the progress that
batch made.

Matching is by subject rather than by patch id, because fixes ported into this
fork are usually rewritten (a different helper, a different test), and
`git cherry` only compares patches. A rewritten port therefore still counts as
"missing" by patch id but is found here by its subject line.

Usage:
    python3 scripts/upstream_gap.py             # summary
    python3 scripts/upstream_gap.py --list      # every missing commit
    python3 scripts/upstream_gap.py --since v0.9.1   # only after that tag
"""

import argparse
import subprocess
import sys

# The commit this fork was cut from. Everything up to it is shared history, so
# only what came after can be missing.
FORK_POINT = "3e22822c1"

# Paths whose commits cannot change how this fork behaves. A commit that
# touches only these is reported separately so the list can be skimmed.
NOISE_PREFIXES = (
    "docs/",
    "website-docs/",
    "CHANGELOG",
    "README",
    "licenses/",
    "frontend/src/i18n/locales/",
)


def git(*args, stdin=None):
    """Run git and return stdout, failing loudly rather than returning ''.

    A silent empty result here would read as "no gaps", which is the one wrong
    answer this script must not give.
    """
    result = subprocess.run(["git", *args], capture_output=True, text=True, input=stdin)
    if result.returncode != 0:
        sys.exit(f"git {' '.join(args)} failed:\n{result.stderr.strip()}")
    return result.stdout


def subjects(shas):
    """sha -> subject line, resolved in one call."""
    if not shas:
        return {}
    out = git("log", "--no-walk", "--stdin", "--format=%H%x00%s", stdin="\n".join(shas))
    pairs = (line.split("\x00", 1) for line in out.splitlines() if "\x00" in line)
    return {sha: subject.strip() for sha, subject in pairs}


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument(
        "--list", action="store_true", help="print every missing commit, not just counts"
    )
    parser.add_argument(
        "--since",
        metavar="REF",
        help="only consider upstream commits after REF (e.g. v0.9.1)",
    )
    args = parser.parse_args()

    git("fetch", "upstream")
    base = FORK_POINT
    upstream = "upstream/main"
    if args.since:
        upstream = f"{args.since}..upstream/main"
    else:
        # Everything upstream built after the point this fork was cut from.
        # Without the lower bound this counts all 1500+ commits of shared
        # history as candidates, which reads as a far larger gap than exists.
        upstream = f"{base}..upstream/main"

    upstream_shas = git("rev-list", "--no-merges", upstream).split()
    local_subjects = set(
        subjects(git("rev-list", "--no-merges", f"{base}..HEAD").split()).values()
    )

    missing, already = [], []
    for sha, subject in subjects(upstream_shas).items():
        (already if subject in local_subjects else missing).append((sha, subject))

    noise = []
    real = []
    chunk = 40
    for start in range(0, len(missing), chunk):
        batch = missing[start : start + chunk]
        out = git(
            "show",
            "--name-only",
            "--format=@@%H",
            *[sha for sha, _ in batch],
        )
        current, files = None, []
        by_sha = dict(batch)

        def classified(files, current):
            if current is None:
                return
            touched = [f for f in files if not f.startswith(NOISE_PREFIXES)]
            entry = (current, by_sha[current])
            (real if touched else noise).append(entry)

        for line in out.splitlines():
            if line.startswith("@@"):
                classified(files, current)
                current, files = line[2:], []
            elif line.strip():
                files.append(line.strip())
        classified(files, current)

    print(f"upstream commits examined : {len(upstream_shas)}")
    print(f"  already have an equivalent: {len(already)}")
    print(f"  no counterpart            : {len(missing)}")
    print(f"    of which documentation only: {len(noise)}")
    print(f"    touching real code        : {len(real)}")

    if args.list:
        print()
        for sha, subject in sorted(real, key=lambda x: x[1]):
            print(f"{sha[:9]}  {subject}")


if __name__ == "__main__":
    main()
