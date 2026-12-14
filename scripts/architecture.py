#!/usr/bin/env python3
"""Checks that the code matches the architecture in docs/architecture.md (docs/STANDARD.md
section 5): the architecture you designed is the one you built.

  scripts/architecture.py          check, and print each component's dependencies
  scripts/architecture.py --list   also list every use between components, with file and line
  scripts/architecture.py --json   print a summary as JSON (for scripts/trend.py)
  scripts/architecture.py --changed  only what changed since the last commit: new imports that
                                   cross the table, and changed files that belong to no
                                   component (the per-edit check; passes with a note when
                                   there is no table yet)

The Components table in docs/architecture.md declares each component, the paths it owns
(folders or files, in backticks) and the components it depends on:

  | Component | Paths | Owns | Depends on |
  | --- | --- | --- | --- |
  | core | `crates/x-core` | names, pure logic | nothing |
  | app | `crates/x-app` | the binary | core |

It fails when:
  - a production source file belongs to no component (code breakdown)
  - a component uses another it doesn't declare (the import that does it is named)
  - components depend on each other in a cycle
  - the table names a path that doesn't exist or a component that isn't in it
A file belongs to the component with the longest path that contains it, so a component can
sit inside another's folder. Tests, scripts, docs and tool configs (*.config.*) aren't checked.
"""

import fnmatch
import json
import os
import pathlib
import re
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import architecture_imports
import changes
import quality

ROOT = quality.ROOT
DOC = ROOT / "docs" / "architecture.md"
NONE = re.compile(r"^\s*(-|—|none|nothing)", re.IGNORECASE)


def cells(line):
    return [c.strip() for c in line.strip().strip("|").split("|")]


def names_in(cell):
    """Backticked names in a cell, or its comma-separated words when nothing is backticked."""
    ticked = re.findall(r"`([^`]+)`", cell)
    return ticked or [w.strip() for w in cell.split(",") if w.strip()]


def read_table():
    """The Components table in docs/architecture.md (see parse_table), or None."""
    return parse_table(DOC.read_text() if DOC.exists() else "")


def parse_table(text):
    """{name: {"paths": [...], "deps": [...]}} from the first table with the needed columns."""
    lines = text.splitlines()
    for i, line in enumerate(lines):
        head = [c.lower() for c in cells(line)] if line.lstrip().startswith("|") else []
        if {"component", "paths", "depends on"} <= set(head):
            return table_rows(lines[i + 2 :], head)
    return None


class TableError(ValueError):
    """The Components table can't be read."""


def table_rows(lines, head):
    col = {name: head.index(name) for name in ("component", "paths", "depends on")}
    table = {}
    for line in lines:
        if not line.lstrip().startswith("|"):
            break
        row = cells(line)
        if len(row) <= max(col.values()):
            raise TableError(f"the Components row '{line.strip()}' has {len(row)} cells, but the table has "
                             f"{len(head)} columns: fill in every column (write 'nothing' for no dependencies)")
        deps = row[col["depends on"]]
        table[row[col["component"]].strip("`")] = {
            "paths": names_in(row[col["paths"]]),
            "deps": [] if NONE.match(deps) else names_in(deps),
        }
    return table


def owner_of(table):
    """A function giving the component with the longest declared path containing a path."""
    bases = sorted(((str((ROOT / p).resolve()), name) for name, c in table.items() for p in c["paths"]),
                   key=lambda b: -len(b[0]))
    cache = {}

    def owner(path):
        key = str(path)
        if key not in cache:
            cache[key] = next((n for b, n in bases if key == b or key.startswith(b + os.sep)), None)
        return cache[key]

    return owner


def checked_files():
    return [p for p in quality.source_files() if not fnmatch.fnmatch(p.name, "*.config.*")]


def table_errors(table):
    errors = []
    for name, comp in table.items():
        errors += [f"{name}: path `{p}` doesn't exist" for p in comp["paths"] if not (ROOT / p).exists()]
        errors += [f"{name}: depends on `{d}`, which isn't in the table" for d in comp["deps"] if d not in table]
    return errors


def edges(files, owner):
    """{(from, to): [(file, line), ...]} for every use that crosses components."""
    found = {}
    for path in files:
        here = owner(path)
        for line, target in architecture_imports.uses(path) if here else []:
            there = owner(target.resolve())
            if here and there and there != here:
                found.setdefault((here, there), []).append((path.relative_to(ROOT), line))
    return found


def cycle(graph):
    """One dependency cycle as a list of components, or None."""
    state = {}

    def visit(node, trail):
        state[node] = "open"
        for nxt in sorted(graph.get(node, ())):
            if state.get(nxt) == "open":
                return trail[trail.index(nxt) :] + [nxt]
            found = None if nxt in state else visit(nxt, trail + [nxt])
            if found:
                return found
        state[node] = "done"
        return None

    for start in sorted(graph):
        found = None if start in state else visit(start, [start])
        if found:
            return found
    return None


def dependency_errors(found, table):
    errors = []
    for (a, b), places in sorted(found.items()):
        if b not in table[a]["deps"]:
            file, line = places[0]
            errors.append(f"{a} uses {b}, which its Depends on doesn't list ({file}:{line}): "
                          f"list it, or move the code so {a} doesn't need it")
    graph = {}
    for a, b in found:
        graph.setdefault(a, set()).add(b)
    loop = cycle(graph)
    if loop:
        errors.append("cycle: " + " -> ".join(loop) + ": break it by moving the shared part inward")
    return errors


def plural(n, word):
    return f"{n} {word}" + ("" if n == 1 else "s")


def report(view, listing):
    """Prints each component's files and uses; view is (files, table, owner, found)."""
    _, table, _, found = view
    print(f"{plural(len(table), 'component')}, {plural(len(found), 'use')} between them")
    for line in [component_line(name, view) for name in table] + notes(view):
        print(line)
    if listing:
        for (a, b), places in sorted(found.items()):
            print(f"  {a} -> {b}: " + ", ".join(f"{f}:{n}" for f, n in places))


def component_line(name, view):
    files, _, owner, found = view
    count = sum(1 for p in files if owner(p) == name)
    uses = ", ".join(sorted(b for a, b in found if a == name)) or "nothing"
    used_by = ", ".join(sorted(a for a, b in found if b == name)) or "nothing"
    return f"  {name}: {plural(count, 'file')}; uses {uses}; used by {used_by}"


def notes(view):
    """Dependencies listed but not used, and file types whose imports aren't read."""
    files, table, _, found = view
    out = []
    for name, comp in table.items():
        unused = [d for d in comp["deps"] if d in table and (name, d) not in found]
        if unused:
            out.append(f"  note: {name} lists {', '.join(unused)} but doesn't use it; drop it if that's settled")
    unread = sorted({p.suffix for p in files if p.suffix.lower() not in architecture_imports.READ})
    if unread:
        out.append(f"  note: imports aren't read for {', '.join(unread)} files: check their dependencies by hand")
    return out


def summary(view, errors):
    """Numbers for the trend record: sizes in code lines, uses, and problems."""
    files, table, owner, found = view
    sizes = {}
    for path in files:
        lines = sum(1 for x in path.read_text(errors="replace").splitlines() if x.strip())
        sizes[owner(path) or "(none)"] = sizes.get(owner(path) or "(none)", 0) + lines
    total = sum(sizes.values()) or 1
    return {"table": table is not None, "components": len(table or {}), "uses": len(found),
            "problems": len(errors), "largest": round(max(sizes.values(), default=0) / total * 100, 1),
            "sizes": sizes}


def main():
    try:
        table = read_table()
    except TableError as error:
        print(f"docs/architecture.md: {error}")
        return 1
    files = checked_files()
    if "--json" in sys.argv:
        return json_main(table, files)
    if "--changed" in sys.argv:
        return changed_main(table, files)
    return check_main(table, files, "--list" in sys.argv)


def check_main(table, files, listing):
    if table is None:
        if not files:
            print("No components declared yet (and no source files).")
            return 0
        print("docs/architecture.md has no Components table with Component, Paths and Depends on columns.")
        return 1
    errors, owner = table_errors(table), owner_of(table)
    loose = [p.relative_to(ROOT).as_posix() for p in files if owner(p) is None]
    errors += [f"{f} belongs to no component: add its path to the table" for f in loose]
    found = edges(files, owner)
    errors += dependency_errors(found, table)
    report((files, table, owner, found), listing)
    for error in errors:
        print(error)
    if errors:
        print("The code doesn't match docs/architecture.md: fix the code, or update the table if the design changed.")
    return 1 if errors else 0


def relative(path):
    return path.relative_to(ROOT).as_posix()


def changed_main(table, files):
    if table is None:
        print("No Components table in docs/architecture.md yet, so imports aren't checked.")
        return 0
    changed, owner = changes.changed_lines(), owner_of(table)
    files = [p for p in files if changed is None or relative(p) in changed]
    errors = table_errors(table)
    errors += [f"{relative(p)} belongs to no component: add its path to the table" for p in files if owner(p) is None]
    errors += new_crossings(table, edges(files, owner), changed)
    print(f"{len(files)} changed source files checked against docs/architecture.md")
    for error in errors:
        print(error)
    return 1 if errors else 0


def new_crossings(table, found, changed):
    """Undeclared uses between components that changed lines make."""
    errors = []
    for (a, b), places in sorted(found.items()):
        new = [(f, n) for f, n in places if changes.touches(changed, f.as_posix(), n, n)]
        if new and b not in table[a]["deps"]:
            errors.append(f"{a} uses {b}, which its Depends on doesn't list ({new[0][0]}:{new[0][1]})")
    return errors


def json_main(table, files):
    owner = owner_of(table or {})
    errors = table_errors(table) if table is not None else ["no Components table"]
    errors += [p for p in files if owner(p) is None] if table is not None else []
    found = edges(files, owner)
    errors += dependency_errors(found, table) if table is not None else []
    print(json.dumps(summary((files, table, owner, found), errors)))
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
