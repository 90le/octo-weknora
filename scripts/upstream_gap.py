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


def try_git(*args):
    """Like git(), but a non-zero exit returns "" instead of ending the run.

    Used where a failure is a normal answer: asking whether a token names an
    object is expected to fail for most tokens.
    """
    result = subprocess.run(["git", *args], capture_output=True, text=True)
    return result.stdout if result.returncode == 0 else ""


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
    local_commits = git("rev-list", "--no-merges", f"{base}..HEAD").split()

    # Two ways a port is recorded here, and both have to count.
    #
    # The subject catches a commit taken as-is (git cherry-pick), which keeps the
    # upstream subject line. The commit id catches a port that was rewritten to
    # fit this fork: the subject is the porter's own, but the message cites the
    # upstream commit it came from, as docs/workflow/upstream.md asks. Matching
    # on subject alone counts every rewritten port as missing forever.
    local_subjects = set(subjects(local_commits).values())
    cited = set()
    for message in git("log", "--no-merges", "--format=%B", f"{base}..HEAD").split("\n"):
        for token in message.split():
            token = token.strip("`'\"()[],.;:")
            if 7 <= len(token) <= 40 and all(c in "0123456789abcdef" for c in token):
                cited.add(token)

    # Two ways a port is recorded here, and both have to count.
    #
    # The subject catches a commit taken as-is (git cherry-pick), which keeps the
    # upstream subject line. Everything else is caught by a citation in the
    # message: the upstream commit id, or the pull request number that ends the
    # upstream subject — a rewritten port names its source instead of repeating
    # the subject line. Matching on the subject alone counts every rewritten
    # port as missing forever, which is how three counts of the same backlog
    # came out three different numbers.
    local_subjects = set(subjects(local_commits).values())
    messages = git("log", "--no-merges", "--format=%B", f"{base}..HEAD")

    # Only tokens that resolve to a commit count: prose is full of long hex
    # strings that are not commit ids (digests, test fixtures, numeric ids), and
    # a prefix match against one of those would retire an unrelated commit.
    candidates = set()
    for token in messages.split():
        token = token.strip("`'\"()[],.;:")
        if 7 <= len(token) <= 40 and all(c in "0123456789abcdef" for c in token):
            candidates.add(token)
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

    missing, already, by_citation = [], [], []
    for sha, subject in subjects(upstream_shas).items():
        if subject in local_subjects:
            already.append((sha, subject))
        elif any(sha.startswith(token) for token in cited) or (
            (ref := PR_REF.search(subject)) and ref.group(1) in cited_refs
        ):
            by_citation.append((sha, subject))
        else:
            missing.append((sha, subject))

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
