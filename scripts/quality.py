#!/usr/bin/env python3
"""Approximate SIG maintainability measures for any project.

This is not SIG's Sigrid tool. It applies the 4-star limits SIG publishes in
"Building Maintainable Software" (Visser et al.) to production code, so the
code base can be held at roughly 4 stars:

  unit size        lines in units > 60: <= 6.9%   > 30: <= 22.3%   > 15: <= 43.7%
  unit complexity  McCabe         > 25: <= 1.5%   > 10: <= 10.0%   >  5: <= 25.2%
  unit interfacing parameters     >= 7: <= 0.7%   >= 5: <=  2.7%   >= 3: <= 13.8%
  duplication      lines in exact repeated 6-line blocks: <= 4.6%

A unit is a function or method; closures and lambdas count toward the function
that holds them. Rust (quality_rust.py), Python (quality_python.py), JavaScript,
TypeScript, Svelte, Vue, C, C++, Java, C# and Go (quality_braces.py) are measured
here, PowerShell with pwsh's own parser (quality_powershell.py), other languages
through lizard (https://github.com/terryyin/lizard) when it is installed. Code
that cannot be measured, or a file that can't be parsed, fails the check.

Left out: tests, examples, benchmarks, vendored and generated code (by name, or marked
"Code generated ... DO NOT EDIT."), any glob listed in scripts/quality-exclude.txt (one
per line), files git ignores, and scripts/, docs/ and build output (target, obj, dist,
build, out) at the project's root or a package's root; src/build or internal/scripts is
measured.

  scripts/quality.py           print the measures, exit 1 if any is over its limit
  scripts/quality.py --list    also list the units that count against each limit
  scripts/quality.py --json    print the measures as JSON (for scripts/trend.py); code it
                               can't measure is listed under "unmeasured" instead of failing
PROJECT_ROOT, if set, measures that folder instead of the one this script is in.
"""

import collections
import csv
import fnmatch
import functools
import io
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import baseline
import quality_braces
import quality_powershell
import quality_python
import quality_rust

strip_rust = quality_rust.strip_rust  # architecture_imports.py reads Rust imports through it

ROOT = pathlib.Path(os.environ.get("PROJECT_ROOT") or pathlib.Path(__file__).parent.parent).resolve()
LIMITS = [
    ("unit size", "loc", [(60, 6.9), (30, 22.3), (15, 43.7)]),
    ("unit complexity", "cc", [(25, 1.5), (10, 10.0), (5, 25.2)]),
    ("unit interfacing", "params", [(6, 0.7), (4, 2.7), (2, 13.8)]),
]
DUPLICATION_LIMIT = 4.6
BLOCK = 6
# Folders left out wherever they are (any folder starting with "." is too).
ANYWHERE_DIRS = {
    "node_modules", "vendor", "third_party", "venv", "__pycache__", "tests", "test", "__tests__",
    "spec", "fixtures", "examples", "benches", "e2e", "generated", "__generated__",
}
# Build output, and the standard's scripts and docs: left out only at the project's root or a
# package's root (a folder with its own manifest), so src/build or internal/scripts is measured.
ROOT_DIRS = {"target", "obj", "dist", "build", "out", "scripts", "docs"}
MANIFESTS = ["package.json", "Cargo.toml", "pyproject.toml", "setup.py", "go.mod", "pom.xml",
             "build.gradle", "build.gradle.kts", "*.csproj", "*.fsproj", "*.vbproj"]
# Every name above at any depth, for older callers; skipped_folder() is the rule quality.py uses.
SKIP_DIRS = ANYWHERE_DIRS | ROOT_DIRS
TEST_FILES = ["test_*.py", "*_test.py", "conftest.py", "*_test.go", "*.test.*", "*.spec.*",
              "*Test.java", "*Tests.java", "*Tests.cs", "*Test.kt", "*.d.ts", "*.generated.*",
              "*.gen.*", "*_pb2.py", "*.pb.go", "*.g.cs", "*.Designer.cs", "*.Tests.ps1",
              "*.gradle.kts"]  # build scripts are configuration, not code
LIZARD_EXTS = {
    ".swift", ".kt", ".kts", ".scala", ".php", ".rb", ".lua", ".m", ".erl", ".zig", ".gd",
    ".sol", ".f90", ".pl", ".r",
}
COMMENT_PREFIXES = ("//", "#", "/*", "*", "--", ";")
GENERATED = re.compile(r"(?m)^\W*Code generated .* DO NOT EDIT\.")


# ---- finding the code -------------------------------------------------------------------

def excludes():
    listed = ROOT / "scripts" / "quality-exclude.txt"
    if not listed.exists():
        return []
    lines = (x.strip() for x in listed.read_text().splitlines())
    return [x for x in lines if x and not x.startswith("#")]


def measured(path, extra):
    rel = path.relative_to(ROOT).as_posix()
    parts = path.relative_to(ROOT).parts
    if skipped_folder(parts[:-1]) or git_ignored(parts):
        return False
    if any(fnmatch.fnmatch(path.name, p) for p in TEST_FILES) or generated(path):
        return False
    return not any(fnmatch.fnmatch(rel, p) for p in extra)


def skipped_folder(folders):
    """Whether a file in these folders (relative to the project) is left out."""
    for k, name in enumerate(folders):
        if name in ANYWHERE_DIRS or name.startswith("."):  # .git, .venv, .claude worktrees
            return True
        if name in ROOT_DIRS and package_root(ROOT.joinpath(*folders[:k])):
            return True
    return False


def git_ignored(parts):
    """Whether git ignores the file at these path parts, or a folder it is in."""
    return any("/".join(parts[:k]) in ignored() for k in range(1, len(parts) + 1))


@functools.cache
def ignored():
    """What git ignores (build output, wherever it is written), relative to the project."""
    out = subprocess.run(["git", "-C", str(ROOT), "-c", "core.quotePath=false", "ls-files", "-z", "--others",
                          "--ignored", "--exclude-standard", "--directory"],
                         capture_output=True, encoding="utf-8", errors="surrogateescape", check=False)
    return {p.rstrip("/") for p in out.stdout.split("\0") if p} if out.returncode == 0 else set()


@functools.cache
def package_root(folder):
    return folder == ROOT or any(next(folder.glob(m), None) for m in MANIFESTS)


def generated(path):
    """A file a tool wrote, marked the standard way ("Code generated ... DO NOT EDIT.")."""
    with path.open(errors="replace") as f:
        return GENERATED.search(f.read(2000)) is not None


def source_files():
    extra = excludes()
    wanted = {".rs", ".py"} | quality_braces.EXTENSIONS | quality_powershell.EXTENSIONS | LIZARD_EXTS
    files = (p for p in ROOT.rglob("*") if p.suffix.lower() in wanted and p.is_file())
    return sorted(p for p in files if measured(p, extra))


# ---- other languages, through lizard ------------------------------------------------------

UNMEASURED = []  # file types lizard was needed for but missing, in --json mode


def lizard_units(paths):
    if not paths:
        return []
    if not shutil.which("lizard"):
        names = sorted({p.suffix for p in paths})
        if "--json" in sys.argv:
            UNMEASURED.extend(names)
            return []
        sys.exit(f"Cannot measure {', '.join(names)} files: install lizard (pip install lizard).")
    out = subprocess.run(["lizard", "--csv", *map(str, paths)], capture_output=True, text=True, check=False)
    return [lizard_row(r) for r in csv.reader(io.StringIO(out.stdout)) if len(r) >= 10]


def lizard_row(r):
    rel = pathlib.Path(r[6]).resolve().relative_to(ROOT).as_posix()
    return {"where": f"{rel}:{r[9]}", "name": r[7], "loc": int(r[0]), "cc": int(r[1]),
            "params": int(r[3]), "last": int(r[10]) if len(r) > 10 else int(r[9])}


def plain_lines(path):
    lines = path.read_text(errors="replace").split("\n")
    return ["" if x.strip().startswith(COMMENT_PREFIXES) else x for x in lines]


# ---- measuring ----------------------------------------------------------------------------

READERS = {".rs": quality_rust.rust_units, ".py": quality_python.python_units}
UNREADABLE = []  # "file: why" for each file its reader couldn't parse; the gate fails on them


def reader_for(path):
    """The reader for a file's language, or None when lizard or pwsh measures it."""
    if path.suffix in quality_braces.EXTENSIONS:
        return quality_braces.units
    return READERS.get(path.suffix)


def read(path, rel):
    """(units, code lines) of one file; one that can't be parsed is listed in UNREADABLE."""
    try:
        return reader_for(path)(path, rel)
    except (SyntaxError, ValueError) as e:  # ValueError: not UTF-8, or a null byte
        UNREADABLE.append(f"{rel}: {why_unreadable(e)}")
        return [], []


def why_unreadable(e):
    if isinstance(e, SyntaxError):
        return f"line {e.lineno}: {e.msg}"
    if isinstance(e, UnicodeDecodeError):
        return f"not UTF-8 text (byte {e.start})"
    return str(e)


def squeezed(text):
    return [re.sub(r"\s+", " ", t.strip()) for t in text]


def scan(only=None):
    """Units and code lines of every measured file, or only of the files named in `only`."""
    units, lines, others, shells = [], {}, [], []
    UNREADABLE.clear()
    for path in source_files():
        rel = path.relative_to(ROOT).as_posix()
        if only is not None and rel not in only:
            continue
        if path.suffix in quality_powershell.EXTENSIONS:
            shells.append(path)
        elif reader_for(path):
            found, text = read(path, rel)
            units.extend(found)
            lines[rel] = squeezed(text)
        else:
            others.append(path)
            lines[rel] = squeezed(plain_lines(path))
    units.extend(lizard_units(others))
    units.extend(powershell_units(shells, lines))
    return units, lines


def powershell_units(paths, lines):
    measured_ = quality_powershell.measure(paths, ROOT)
    if measured_ is None and "--json" in sys.argv:
        UNMEASURED.append(".ps1")
        return []
    if measured_ is None:
        sys.exit("Cannot measure .ps1 files: install PowerShell 7.4 or later (pwsh).")
    lines.update({rel: squeezed(text) for rel, text in measured_[1].items()})
    return measured_[0]


def duplication(lines):
    kept = {rel: [t for t in ts if t and t not in "{}();,"] for rel, ts in lines.items()}
    seen = collections.defaultdict(list)
    for rel, ts in kept.items():
        for i in range(len(ts) - BLOCK + 1):
            seen[tuple(ts[i : i + BLOCK])].append((rel, i))
    dup = {(rel, i + k) for occ in seen.values() if len(occ) > 1 for rel, i in occ for k in range(BLOCK)}
    total = sum(len(ts) for ts in kept.values())
    return (len(dup) / total * 100 if total else 0.0), sorted({rel for rel, _ in dup})


def report_limit(units, total, limit, listing):
    name, key, bands = limit
    ok, cells = True, []
    for lower, cap in bands:
        share = sum(u["loc"] for u in units if u[key] > lower) / total * 100 if total else 0.0
        ok &= share <= cap
        cells.append(f">{lower}: {share:4.1f}% (max {cap}){' OVER' if share > cap else ''}")
    print(f"{name:17} " + "   ".join(cells))
    if listing:
        for u in sorted((u for u in units if u[key] > bands[-1][0]), key=lambda u: -u[key]):
            print(f"    {u[key]:4} {u['where']} {u['name']} ({u['loc']} lines, cc {u['cc']})")
    return ok


def measures(units, lines):
    """The measures as numbers: each limit's share, duplication, and which are over."""
    total = sum(u["loc"] for u in units)
    found = {"units": len(units), "lines": total, "shares": {}, "over": [], "unmeasured": UNMEASURED,
             "unreadable": UNREADABLE}
    for _, key, bands in LIMITS:
        for lower, cap in bands:
            share = sum(u["loc"] for u in units if u[key] > lower) / total * 100 if total else 0.0
            found["shares"][f"{key}>{lower}"] = round(share, 1)
            if share > cap:
                found["over"].append(f"{key}>{lower}")
    dup = duplication(lines)[0]
    found["shares"]["duplication"] = round(dup, 1)
    if dup > DUPLICATION_LIMIT:
        found["over"].append("duplication")
    return found


def caps():
    """{measure: limit} in the keys measures() uses."""
    found = {f"{key}>{lower}": cap for _, key, bands in LIMITS for lower, cap in bands}
    return found | {"duplication": DUPLICATION_LIMIT}


def print_measures(units, lines, listing):
    """Print every measure; whether all are within their limits."""
    total = sum(u["loc"] for u in units)
    print(f"{len(units)} production units, {total} lines in units")
    reports = [report_limit(units, total, limit, listing) for limit in LIMITS]  # print every limit
    dup, files = duplication(lines)
    print(f"duplication       {dup:4.1f}% (max {DUPLICATION_LIMIT}){' OVER' if dup > DUPLICATION_LIMIT else ''}")
    if listing and files:
        print("    in " + ", ".join(files))
    return all(reports) and dup <= DUPLICATION_LIMIT


def held_by_baseline(units, lines):
    """Whether measures over their limits are no worse than the recorded baseline."""
    worse = baseline.worse_measures(measures(units, lines))
    if worse == []:
        print("Over the 4-star limits, but no worse than scripts/quality-baseline.json: passing.")
        print("New and changed code is held to the limits in full (scripts/check.sh --loop).")
        return True
    if worse:
        print("Worse than scripts/quality-baseline.json: " + ", ".join(worse))
    print("Some measures are over the 4-star limit: split or simplify the units listed by --list.")
    return False


def print_unreadable():
    if UNREADABLE:
        print("These files can't be parsed, so they weren't measured; fix them:")
        print("\n".join(f"    {x}" for x in UNREADABLE))


def main():
    units, lines = scan()
    if "--json" in sys.argv:
        found = measures(units, lines)
        print(json.dumps(found))
        return 1 if found["over"] or UNREADABLE else 0
    ok = print_measures(units, lines, "--list" in sys.argv) or held_by_baseline(units, lines)
    print_unreadable()
    return 0 if ok and not UNREADABLE else 1


if __name__ == "__main__":
    sys.exit(main())
