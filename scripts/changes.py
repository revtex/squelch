"""What changed since the last commit, for the scoped checks (scripts/check.sh --loop).

changed_lines() maps each changed file (path relative to the project) to the set of line
numbers that are new or edited, or to None when the whole file is new. It returns None when
there is no commit to compare with, meaning everything counts as changed.
"""

import os
import pathlib
import re
import subprocess

ROOT = pathlib.Path(os.environ.get("PROJECT_ROOT") or pathlib.Path(__file__).parent.parent).resolve()


def git(*args):
    out = subprocess.run(["git", "-C", str(ROOT), *args], capture_output=True, text=True)
    return out.stdout if out.returncode == 0 else None


def hunks(diff):
    """{file: set of new-side line numbers} from `git diff -U0` output."""
    found, current = {}, None
    for line in diff.splitlines():
        if line.startswith("+++ "):
            current = line[6:] if line.startswith("+++ b/") else None
            if current:
                found.setdefault(current, set())
            continue
        m = re.match(r"@@ -\S+ \+(\d+)(?:,(\d+))? @@", line)
        if m and current:
            start, count = int(m.group(1)), int(m.group(2) or 1)
            # A pure deletion (count 0) still touches the lines on either side of it.
            found[current] |= set(range(start, start + count)) if count else {start, start + 1}
    return found


def changed_lines():
    if git("rev-parse", "--verify", "HEAD") is None:
        return None
    found = hunks(git("diff", "-U0", "HEAD") or "")
    for rel in (git("ls-files", "--others", "--exclude-standard") or "").splitlines():
        found[rel] = None
    return found


def touches(changed, rel, first, last):
    """Whether lines first..last of rel were changed."""
    if changed is None:
        return True
    if rel not in changed:
        return False
    lines = changed[rel]
    return lines is None or any(first <= n <= last for n in lines)
