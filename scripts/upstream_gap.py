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
    python3 scripts/upstream_gap.py --through REF --local origin/main  # frozen comparison
    python3 scripts/upstream_gap.py --list      # every missing commit
    python3 scripts/upstream_gap.py --since v0.9.1   # only after that tag
"""

import argparse
from collections import Counter
import re
import subprocess
import sys

# The pull request number that ends an upstream subject, as in "… (#6804)".
PR_REF = re.compile(r"#(\d+)\)?\s*$")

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


def resolve_commit(ref):
    return git("rev-parse", "--verify", "--end-of-options", f"{ref}^{{commit}}").strip()


def select_tips(through, local):
    if through is None:
        git("fetch", "upstream")
    return resolve_commit(through or "upstream/main"), resolve_commit(local)


def citation_candidates(messages):
    """Collect bare and upstream-qualified hashes for Git object verification."""
    candidates = set()
    for token in messages.split():
        token = token.strip("`'\"()[],.;:")
        token = token.removeprefix("Tencent/WeKnora@")
        if re.fullmatch(r"[0-9a-f]{7,40}", token):
            candidates.add(token)
    return candidates


def match_commits(upstream, local, cited, cited_refs):
    """Repeated titles alone cannot identify which patch was ported."""
    counts = Counter(upstream.values())
    local_subjects = set(local.values())
    missing, already, by_citation = [], [], []
    for sha, subject in upstream.items():
        if sha in local or (counts[subject] == 1 and subject in local_subjects):
            already.append((sha, subject))
        elif sha in cited or (
            (ref := PR_REF.search(subject)) and ref.group(1) in cited_refs
        ):
            by_citation.append((sha, subject))
        else:
            missing.append((sha, subject))
    return missing, already, by_citation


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
    parser.add_argument(
        "--through", metavar="REF", help="use this upstream tip without fetching upstream"
    )
    parser.add_argument(
        "--local", metavar="REF", default="HEAD", help="compare against this local ref (default HEAD)"
    )
    args = parser.parse_args()

    tip, local = select_tips(args.through, args.local)
    base = FORK_POINT
    start = resolve_commit(args.since) if args.since else base
    upstream_shas = git("rev-list", "--no-merges", f"{start}..{tip}").split()
    local_range = f"{base}..{local}"
    local_commits = git("rev-list", "--no-merges", local_range).split()
    messages = git("log", "--no-merges", "--format=%B", local_range)

    # Only tokens that resolve to a commit count: prose is full of long hex
    # strings that are not commit ids (digests, test fixtures, numeric ids), and
    # a prefix match against one of those would retire an unrelated commit.
    candidates = citation_candidates(messages)
    cited = set()
    if candidates:
        # One call rather than one per token: `--batch-check` answers for every
        # name at once and prints "missing" for the ones that are not objects.
        check = git(
            "cat-file",
            "--batch-check=%(objectname) %(objecttype)",
            stdin="\n".join(sorted(candidates)),
        )
        for line in check.splitlines():
            parts = line.split()
            if len(parts) == 2 and parts[1] in ("commit", "tag"):
                cited.add(parts[0])
    cited_refs = set(re.findall(r"#(\d+)", messages))

    missing, already, by_citation = match_commits(
        subjects(upstream_shas), subjects(local_commits), cited, cited_refs
    )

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

    print(f"upstream tip: {tip}")
    print(f"local tip   : {local}")
    print(f"upstream commits examined : {len(upstream_shas)}")
    print(f"  same subject as a local commit : {len(already)}")
    print(f"  cited by a local commit message: {len(by_citation)}")
    print(f"  no counterpart                 : {len(missing)}")
    print(f"    of which documentation only : {len(noise)}")
    print(f"    touching real code         : {len(real)}")

    if args.list:
        print()
        for sha, subject in sorted(real, key=lambda x: x[1]):
            print(f"{sha[:9]}  {subject}")


if __name__ == "__main__":
    main()
