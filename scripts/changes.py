"""What changed since the last commit, for the scoped checks (scripts/check.sh --loop).

changed_lines() maps each changed file (path relative to the project) to the set of line
numbers that are new or edited, or to None when the whole file is new. It returns None when
there is no commit to compare with, meaning everything counts as changed.

since_head() gives each changed file's path at the last commit (a rename is followed) and its
hunks; old_span() maps a line of the file now to where it was then.
"""

import functools
import os
import pathlib
import re
import subprocess

ROOT = pathlib.Path(os.environ.get("PROJECT_ROOT") or pathlib.Path(__file__).parent.parent).resolve()
HUNK = re.compile(r"(?m)^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@")
C_ESCAPES = {b"a": b"\a", b"b": b"\b", b"t": b"\t", b"n": b"\n", b"v": b"\v", b"f": b"\f", b"r": b"\r"}


def git(*args):
    """git's output, with paths as they are rather than quoted, or None when it fails."""
    out = subprocess.run(["git", "-C", str(ROOT), "-c", "core.quotePath=false", *args], capture_output=True,
                         encoding="utf-8", errors="surrogateescape", check=False)
    return out.stdout if out.returncode == 0 else None


def c_escape(m):
    code = m.group(1)
    return bytes([int(code, 8)]) if code[:1].isdigit() else C_ESCAPES.get(code, code)


def unquote(name):
    """A path as a diff header writes it: with a tab after it when it holds a space, and in C
    quotes when it holds a quote, a backslash or a control character."""
    name = name.removesuffix("\t")
    if not (len(name) > 1 and name.startswith('"') and name.endswith('"')):
        return name
    raw = re.sub(rb"\\([0-7]{3}|.)", c_escape, name[1:-1].encode("utf-8", "surrogateescape"))
    return raw.decode("utf-8", "surrogateescape")


def header_path(head, marker):
    """The path on the `--- a/` or `+++ b/` line of a file's diff header, or None (/dev/null)."""
    m = re.search(rf"(?m)^{re.escape(marker)} (.*)$", head)
    name = unquote(m.group(1)) if m else ""
    return name[2:] if name.startswith(("a/", "b/")) else None


def hunk(m):
    """(old start, old count, new start, new count). A start is the first line of its side
    even when the count is 0, where git gives the line before."""
    a, b, c, d = int(m.group(1)), int(m.group(2) or 1), int(m.group(3)), int(m.group(4) or 1)
    return a + (b == 0), b, c + (d == 0), d


def file_diffs(diff):
    """{path now: (path at the last commit, [hunks])} from `git diff -M -U0` output."""
    found = {}
    for chunk in re.split(r"(?m)^diff --git ", diff)[1:]:
        head = chunk.split("\n@@", 1)[0]  # content lines start with + - or a space, never @@
        new = header_path(head, "+++")
        if new:
            found[new] = (header_path(head, "---") or new, [hunk(m) for m in HUNK.finditer(chunk)])
    return found


@functools.cache
def since_head():
    """file_diffs() of the work tree against the last commit, or None when there is none."""
    if git("rev-parse", "--verify", "HEAD") is None:
        return None
    diff = git("diff", "--no-color", "--no-ext-diff", "--relative", "-M", "-U0",
               "--src-prefix=a/", "--dst-prefix=b/", "HEAD")
    return file_diffs(diff or "")


def new_lines(hunks):
    """The lines a change added or edited; a pure deletion touches the lines on either side."""
    found = set()
    for _, _, c, d in hunks:
        found |= set(range(c, c + d)) if d else {c - 1, c}
    return found


def changed_lines():
    diffs = since_head()
    if diffs is None:
        return None
    found = {rel: new_lines(hunks) for rel, (_, hunks) in diffs.items()}
    return found | dict.fromkeys(untracked())


def untracked():
    """New files git doesn't track yet (and doesn't ignore)."""
    listed = git("ls-files", "-z", "--others", "--exclude-standard") or ""
    return [rel for rel in listed.split("\0") if rel]


def old_span(hunks, line):
    """(first, last) of where a line of the file now was at the last commit: the same line
    shifted when it is unchanged, the lines it replaced when it was edited, None when added."""
    shift = 0
    for a, b, c, d in hunks:
        if line < c:
            break
        if line < c + d:
            return (a, a + b - 1) if b else None
        shift = a + b - c - d
    return line + shift, line + shift


def touches(changed, rel, first, last):
    """Whether lines first..last of rel were changed."""
    if changed is None:
        return True
    if rel not in changed:
        return False
    lines = changed[rel]
    return lines is None or any(first <= n <= last for n in lines)
