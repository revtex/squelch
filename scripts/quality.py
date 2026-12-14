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
that holds them. Rust, Python, JavaScript, TypeScript, Svelte, Vue, C, C++,
Java, C# and Go are measured here (brace languages in quality_braces.py), PowerShell
with pwsh's own parser (quality_powershell.py); other
languages through lizard (https://github.com/terryyin/lizard) when it is
installed. Code that cannot be measured fails the check.

Left out: tests, examples, benchmarks, vendored and generated code (by name, or marked
"Code generated ... DO NOT EDIT."), scripts/,
and any glob listed in scripts/quality-exclude.txt (one per line).

  scripts/quality.py           print the measures, exit 1 if any is over its limit
  scripts/quality.py --list    also list the units that count against each limit
  scripts/quality.py --json    print the measures as JSON (for scripts/trend.py); code it
                               can't measure is listed under "unmeasured" instead of failing
PROJECT_ROOT, if set, measures that folder instead of the one this script is in.
"""

import ast
import collections
import csv
import fnmatch
import io
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import baseline  # noqa: E402  (beside this file; -I leaves it off the path)
import quality_braces  # noqa: E402
import quality_powershell  # noqa: E402

ROOT = pathlib.Path(os.environ.get("PROJECT_ROOT") or pathlib.Path(__file__).parent.parent).resolve()
LIMITS = [
    ("unit size", "loc", [(60, 6.9), (30, 22.3), (15, 43.7)]),
    ("unit complexity", "cc", [(25, 1.5), (10, 10.0), (5, 25.2)]),
    ("unit interfacing", "params", [(6, 0.7), (4, 2.7), (2, 13.8)]),
]
DUPLICATION_LIMIT = 4.6
BLOCK = 6
SKIP_DIRS = {
    ".git", ".hg", ".svn", "target", "node_modules", "vendor", "third_party", "venv", ".venv",
    "__pycache__", ".tox", ".mypy_cache", "tests", "test", "__tests__",
    "spec", "fixtures", "examples", "benches", "scripts", "docs", "e2e", ".svelte-kit",
    "generated", "__generated__", "obj",
}
# Build output folders, skipped only outside a src folder: src/build is source code.
OUTPUT_DIRS = {"dist", "build", "out"}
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
    folders = path.relative_to(ROOT).parts[:-1]
    if SKIP_DIRS & set(folders) or any(f.startswith(".") for f in folders):  # .git, .claude worktrees
        return False
    outside_src = folders[: folders.index("src")] if "src" in folders else folders
    if OUTPUT_DIRS & set(outside_src):
        return False
    if any(fnmatch.fnmatch(path.name, p) for p in TEST_FILES) or generated(path):
        return False
    return not any(fnmatch.fnmatch(rel, p) for p in extra)


def generated(path):
    """A file a tool wrote, marked the standard way ("Code generated ... DO NOT EDIT.")."""
    with path.open(errors="replace") as f:
        return GENERATED.search(f.read(2000)) is not None


def source_files():
    extra = excludes()
    wanted = {".rs", ".py"} | quality_braces.EXTENSIONS | quality_powershell.EXTENSIONS | LIZARD_EXTS
    files = (p for p in ROOT.rglob("*") if p.suffix.lower() in wanted and p.is_file())
    return sorted(p for p in files if measured(p, extra))


# ---- Rust ---------------------------------------------------------------------------------

def blank_comment(src, i):
    if src.startswith("//", i):
        j = src.find("\n", i)
        return "", len(src) if j < 0 else j
    j = src.find("*/", i)
    j = len(src) if j < 0 else j + 2
    return "\n" * src.count("\n", i, j), j


def blank_string(src, i, raw):
    if raw:
        end = '"' + raw.group(1)
        j = src.find(end, i + len(raw.group(0)))
        j = len(src) if j < 0 else j + len(end)
    else:
        j = i + 1
        while j < len(src) and src[j] != '"':
            j += 2 if src[j] == "\\" else 1
        j += 1
    return '""' + "\n" * src.count("\n", i, j), j


def raw_string_at(src, i):
    if src[i] != "r" or (i > 0 and (src[i - 1].isalnum() or src[i - 1] == "_")):
        return None
    return re.match(r'r(#*)"', src[i : i + 10])


def strip_rust(src):
    """Blank out comments and string contents, keeping line numbers."""
    out, i = [], 0
    while i < len(src):
        raw = raw_string_at(src, i)
        char = re.match(r"'(\\.|[^\\'])'", src[i : i + 5]) if src[i] == "'" else None
        if src.startswith(("//", "/*"), i):
            text, i = blank_comment(src, i)
        elif raw or src[i] == '"':
            text, i = blank_string(src, i, raw)
        elif char:
            text, i = "' '", i + len(char.group(0))
        else:
            text, i = src[i], i + 1
        out.append(text)
    return "".join(out)


def closing(s, i, pair):
    depth = 1
    while i < len(s) and depth:
        depth += {pair[0]: 1, pair[1]: -1}.get(s[i], 0)
        i += 1
    return i


def split_top_level(text):
    depth, parts, cur = 0, [], ""
    for ch in text:
        depth += 1 if ch in "<([" else -1 if ch in ">)]" else 0
        if ch == "," and depth == 0:
            parts.append(cur)
            cur = ""
        else:
            cur += ch
    return parts + [cur]


def rust_params(text):
    self_arg = re.compile(r"\s*&?\s*('\w+\s+)?(mut\s+)?self(\s*:.*)?\s*", re.S)
    return sum(1 for p in split_top_level(text) if p.strip() and not self_arg.fullmatch(p))


RUST_BRANCH = re.compile(r"\b(if|while|for|loop)\b|&&|\|\||\?|=>")


def rust_unit(rel, s, fm):
    close = closing(s, fm.end(), "()")
    brace, semi = s.find("{", close), s.find(";", close)
    if brace < 0 or 0 <= semi < brace:
        return None
    end = closing(s, brace + 1, "{}")
    body = s[brace:end]
    return {
        "where": f"{rel}:{s.count(chr(10), 0, fm.start()) + 1}",
        "name": fm.group(1),
        "loc": sum(1 for x in s[fm.start() : end].split("\n") if x.strip()),
        "cc": 1 + len(RUST_BRANCH.findall(body)) - len(re.findall(r"\bmatch\b", body)),
        "params": rust_params(s[fm.end() : close - 1]),
        "last": s.count("\n", 0, end) + 1,
    }


def rust_units(path, rel):
    s = strip_rust(path.read_text())
    for tests in reversed(list(re.finditer(r"#\[cfg\(test\)\]\s*mod\s+\w+\s*\{", s))):
        end = closing(s, tests.end(), "{}")  # blank the test module, keeping line numbers
        s = s[: tests.start()] + re.sub(r"[^\n]", " ", s[tests.start() : end]) + s[end:]
    found = (rust_unit(rel, s, m) for m in re.finditer(r"\bfn\s+(\w+)\s*(<[^{;]*?>)?\s*\(", s))
    return [u for u in found if u], s.split("\n")


# ---- Python -------------------------------------------------------------------------------

PY_BRANCH = (ast.If, ast.IfExp, ast.For, ast.AsyncFor, ast.While, ast.ExceptHandler,
             ast.Assert, ast.comprehension)
FUNCS = (ast.FunctionDef, ast.AsyncFunctionDef)


def py_complexity(node):
    cc = 1
    for n in walk_own(node):
        cc += isinstance(n, PY_BRANCH)
        cc += len(n.values) - 1 if isinstance(n, ast.BoolOp) else 0
        cc += len(n.ifs) if isinstance(n, ast.comprehension) else 0
        cc += len(n.cases) - 1 if isinstance(n, ast.Match) else 0
    return cc


def walk_own(node):
    """The nodes of a function, without the functions and classes nested in it."""
    todo = list(ast.iter_child_nodes(node))
    while todo:
        n = todo.pop()
        if not isinstance(n, (*FUNCS, ast.ClassDef)):
            yield n
            todo.extend(ast.iter_child_nodes(n))


def py_lines(node, code_lines):
    own = set(range(node.lineno, node.end_lineno + 1))
    for n in ast.walk(node):
        if n is not node and isinstance(n, (*FUNCS, ast.ClassDef)):
            own -= set(range(n.lineno, n.end_lineno + 1))
    return len(own & code_lines)


def py_params(node):
    a = node.args
    names = [x.arg for x in a.posonlyargs + a.args + a.kwonlyargs]
    names += [x.arg for x in (a.vararg, a.kwarg) if x]
    return len(names) - (1 if names[:1] in (["self"], ["cls"]) else 0)


def py_code_lines(src, tree):
    docs = set()
    for n in ast.walk(tree):
        body = getattr(n, "body", None)
        first = body[0] if isinstance(body, list) and body else None
        if isinstance(first, ast.Expr) and isinstance(getattr(first, "value", None), ast.Constant):
            docs |= set(range(first.lineno, first.end_lineno + 1))
    lines = src.split("\n")
    return {i for i, t in enumerate(lines, 1) if t.strip() and not t.strip().startswith("#")} - docs


def python_units(path, rel):
    src = path.read_text()
    tree = ast.parse(src)
    code = py_code_lines(src, tree)
    units = [
        {"where": f"{rel}:{n.lineno}", "name": n.name, "loc": py_lines(n, code),
         "cc": py_complexity(n), "params": py_params(n), "last": n.end_lineno}
        for n in ast.walk(tree) if isinstance(n, FUNCS)
    ]
    lines = src.split("\n")
    return units, [lines[i - 1] if i in code else "" for i in range(1, len(lines) + 1)]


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
    out = subprocess.run(["lizard", "--csv", *map(str, paths)], capture_output=True, text=True)
    return [lizard_row(r) for r in csv.reader(io.StringIO(out.stdout)) if len(r) >= 10]


def lizard_row(r):
    rel = pathlib.Path(r[6]).resolve().relative_to(ROOT).as_posix()
    return {"where": f"{rel}:{r[9]}", "name": r[7], "loc": int(r[0]), "cc": int(r[1]),
            "params": int(r[3]), "last": int(r[10]) if len(r) > 10 else int(r[9])}


def plain_lines(path):
    lines = path.read_text(errors="replace").split("\n")
    return ["" if x.strip().startswith(COMMENT_PREFIXES) else x for x in lines]


# ---- measuring ----------------------------------------------------------------------------

READERS = {".rs": rust_units, ".py": python_units}


def scan(only=None):
    """Units and code lines of every measured file, or only of the files named in `only`."""
    units, lines, others, shells = [], {}, [], []
    for path in source_files():
        if only is not None and path.relative_to(ROOT).as_posix() not in only:
            continue
        if path.suffix in quality_powershell.EXTENSIONS:
            shells.append(path)
            continue
        rel = path.relative_to(ROOT).as_posix()
        reader = READERS.get(path.suffix) or (
            quality_braces.units if path.suffix in quality_braces.EXTENSIONS else None
        )
        if reader:
            found, text = reader(path, rel)
            units.extend(found)
        else:
            others.append(path)
            text = plain_lines(path)
        lines[rel] = [re.sub(r"\s+", " ", t.strip()) for t in text]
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
    lines.update({rel: [re.sub(r"\s+", " ", t.strip()) for t in text] for rel, text in measured_[1].items()})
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
    found = {"units": len(units), "lines": total, "shares": {}, "over": [], "unmeasured": UNMEASURED}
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


def main():
    listing = "--list" in sys.argv
    units, lines = scan()
    if "--json" in sys.argv:
        found = measures(units, lines)
        print(json.dumps(found))
        return 1 if found["over"] else 0
    total = sum(u["loc"] for u in units)
    print(f"{len(units)} production units, {total} lines in units")
    reports = [report_limit(units, total, limit, listing) for limit in LIMITS]  # print every limit
    ok = all(reports)
    dup, files = duplication(lines)
    ok &= dup <= DUPLICATION_LIMIT
    print(f"duplication       {dup:4.1f}% (max {DUPLICATION_LIMIT}){' OVER' if dup > DUPLICATION_LIMIT else ''}")
    if listing and files:
        print("    in " + ", ".join(files))
    if ok:
        return 0
    worse = baseline.worse_measures(measures(units, lines))
    if worse == []:
        print("Over the 4-star limits, but no worse than scripts/quality-baseline.json: passing.")
        print("New and changed code is held to the limits in full (scripts/check.sh --loop).")
        return 0
    if worse:
        print("Worse than scripts/quality-baseline.json: " + ", ".join(worse))
    print("Some measures are over the 4-star limit: split or simplify the units listed by --list.")
    return 1


if __name__ == "__main__":
    sys.exit(main())
