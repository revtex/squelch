#!/usr/bin/env python3
"""Lets an existing project adopt the standard without fixing everything first
(docs/STANDARD.md, "Adopting the standard in an existing project").

  scripts/baseline.py --record   record where the project stands now, in
                                 scripts/quality-baseline.json: each 4-star measure over its
                                 limit, and each source file over 450 lines
  scripts/baseline.py long-files the file-length gate of scripts/check.sh: fails on a file over
                                 450 lines unless the baseline lists it
  scripts/baseline.py long-files --changed
                                 the per-edit gate (scripts/loop-check.sh): only files changed
                                 since the last commit; one that was already over 450 lines
                                 there (under its old name, if it was renamed) is a note

With a baseline, the full checks fail only where the code got worse than it was: a measure over
its limit may not rise above its recorded share, and a file over 450 lines that isn't listed
fails. New code meets the standard in full (scripts/loop-check.sh). Recording a baseline again
is a loosened rule (scripts/rule_changes.py lists it), so it needs the user's OK.
"""

import datetime
import json
import os
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(os.environ.get("PROJECT_ROOT") or pathlib.Path(__file__).parent.parent).resolve()
FILE = ROOT / "scripts" / "quality-baseline.json"
LIMIT = 450
SLACK = 0.05  # percentage points: rounding, not room to grow
PRUNE = {"target", "node_modules", "vendor", ".venv", "venv", "__pycache__"}
OUTPUT = {"dist", "build", "out"}  # build output, but source code inside a src folder
# Every file the 450-line limit covers, by extension (compared in lower case): each language
# scripts/quality.py measures, plus shell scripts. The full and the per-edit checks both use it.
SOURCE = {
    ".rs", ".py", ".pyi", ".go", ".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".hxx", ".java",
    ".kt", ".kts", ".cs", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".svelte",
    ".vue", ".swift", ".rb", ".php", ".lua", ".scala", ".m", ".erl", ".zig", ".gd", ".sol", ".f90",
    ".pl", ".r", ".ps1", ".psm1", ".sh", ".bash",
}


def load():
    return json.loads(FILE.read_text()) if FILE.exists() else None


def is_source(rel):
    return pathlib.PurePath(rel).suffix.lower() in SOURCE


def line_count(path):
    return len(path.read_bytes().splitlines()) if path.is_file() else 0


def long_files():
    """{path: lines} for every source file over LIMIT lines, tests and scripts included."""
    found = {}
    for folder, dirs, files in os.walk(ROOT):
        in_src = "src" in pathlib.Path(folder).relative_to(ROOT).parts
        dirs[:] = sorted(d for d in dirs if d not in PRUNE and not d.startswith(".")
                         and (in_src or d not in OUTPUT))
        for name in files:
            path = pathlib.Path(folder, name)
            if is_source(name):
                n = line_count(path)
                if n > LIMIT:
                    found[path.relative_to(ROOT).as_posix()] = n
    return found


def worse_measures(found):
    """Measures over their limit that the baseline doesn't cover. None when there's no baseline."""
    base = load()
    if base is None:
        return None
    recorded = base.get("measures", {})
    return [k for k in found["over"] if k not in recorded or found["shares"][k] > recorded[k] + SLACK]


def check_long_files():
    found, base = long_files(), (load() or {}).get("long_files", {})
    held = {p: n for p, n in found.items() if p in base}
    bad = {p: n for p, n in found.items() if p not in base}
    grew = {p: n for p, n in held.items() if n > base[p]}
    if held:
        print(f"Note: {len(held)} files over {LIMIT} lines are listed in the baseline (not blocking).")
    if grew:
        print("These grew since the baseline; put new code in new files where you can:")
        print("\n".join(f"{n} {p} (was {base[p]})" for p, n in sorted(grew.items())))
    if bad:
        print(f"These files are over {LIMIT} lines; split them by responsibility:")
        print("\n".join(f"{n} {p}" for p, n in sorted(bad.items())))
    return 1 if bad else 0


def record():
    sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
    import quality  # noqa: PLC0415  (only needed here; it scans the whole project)

    found = quality.measures(*quality.scan())
    data = {
        "recorded": datetime.date.today().isoformat(),
        "measures": {k: found["shares"][k] for k in found["over"]},
        "long_files": long_files(),
    }
    FILE.write_text(json.dumps(data, indent=2) + "\n")
    print(f"Recorded {len(data['measures'])} measures over their limit and "
          f"{len(data['long_files'])} files over {LIMIT} lines in {FILE.relative_to(ROOT)}")
    return 0


def git(*args):
    """git's output (run in ROOT), or None when git fails: no repository, or no commit."""
    out = subprocess.run(["git", "-C", str(ROOT), *args], capture_output=True, check=False)
    return out.stdout.decode(errors="surrogateescape") if out.returncode == 0 else None


def renamed(fields):
    """{path: its path at the last commit} from `git diff -z --name-status` fields."""
    found, i = {}, 0
    while i + 1 < len(fields):
        width = 3 if fields[i].startswith("R") else 2
        found[fields[i + width - 1]] = fields[i + 1]
        i += width
    return found


def split(text):
    return [part for part in (text or "").split("\0") if part]


def changed_files():
    """{path: its path at the last commit} for each file changed since then (None for a new
    one), renames followed; None when there is no commit. Paths are relative to ROOT."""
    if git("rev-parse", "--verify", "-q", "HEAD") is None:
        return None
    found = renamed(split(git("diff", "-z", "--name-status", "-M", "--relative", "HEAD")))
    found.update(dict.fromkeys(split(git("ls-files", "-z", "--others", "--exclude-standard"))))
    return found


def lines_at_head(rel):
    text = git("show", f"HEAD:./{rel}") if rel else None
    return len(text.encode(errors="surrogateescape").splitlines()) if text else 0


def over_limit(changed):
    """[(path, lines now, lines at the last commit, its name there)] for each changed source
    file over LIMIT."""
    now = {rel: line_count(ROOT / rel) for rel in changed if is_source(rel)}
    return [(rel, n, lines_at_head(changed[rel]), changed[rel]) for rel, n in sorted(now.items()) if n > LIMIT]


def renamed_from(rel, old):
    return "" if old == rel else f" as {old}"


def show(title, lines):
    if lines:
        print(title)
        print("\n".join(lines))


def check_changed():
    changed = changed_files()
    if changed is None:  # no commit yet: everything is new
        changed = dict.fromkeys(long_files())
    over = over_limit(changed)
    show(f"Note: these files were already over {LIMIT} lines (not blocking); put new code in new files:",
         [f"{n} {rel} (was {was}{renamed_from(rel, old)})" for rel, n, was, old in over if was > LIMIT])
    bad = [f"{n} {rel}" for rel, n, was, _ in over if was <= LIMIT]
    show(f"These files are over {LIMIT} lines; split them by responsibility:", bad)
    return 1 if bad else 0


def main():
    if "--record" in sys.argv:
        return record()
    if "long-files" in sys.argv:
        return check_changed() if "--changed" in sys.argv else check_long_files()
    print(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main())
