#!/usr/bin/env python3
"""The per-edit maintainability check (scripts/loop-check.sh): only functions changed since the
last commit, each held to the standard's hard caps (docs/STANDARD.md, "Writing code that
passes"): 30 lines, 10 branch points, 4 parameters.

It ratchets, so it works on a project that is already over the limits:
  - a new function over a cap fails
  - a function that was already over a cap fails only if the change made it worse
  - one that was already over and didn't get worse is listed as a note, not a failure
A changed function is matched with what it was at the last commit through the diff: where its
first line was then (following a rename), so a new function never borrows an old one's sizes.
A file that can't be parsed fails too.

  scripts/quality_changed.py
"""

import pathlib
import sys
import tempfile

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import changes
import quality

HARD_CAPS = [("loc", 30, "lines"), ("cc", 10, "complexity"), ("params", 4, "parameters")]


def place(u):
    """(file, first line) of a unit."""
    rel, line = u["where"].rsplit(":", 1)
    return rel, int(line)


def units_at_head(rels):
    """{file: [units]} for these files as they were at the last commit. Files only lizard
    reads, and files that didn't parse then, are left out, so their changed functions count as
    new."""
    old = {}
    with tempfile.TemporaryDirectory() as tmp:
        for rel in rels:
            text = changes.git("show", f"HEAD:./{rel}")
            path = pathlib.Path(tmp, rel)
            reader = quality.reader_for(path)
            if text is None or reader is None:
                continue
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding="utf-8", errors="surrogateescape")
            try:
                old[rel] = reader(path, rel)[0]
            except (SyntaxError, ValueError):
                continue
    return old


def counterpart(u, old):
    """The unit u was at the last commit, or None when it is new. The diff maps u's first line
    back (through a rename too); an old unit starting there is the one."""
    rel, first = place(u)
    old_rel, hunks = (changes.since_head() or {}).get(rel, (rel, []))
    span = changes.old_span(hunks, first)
    there = [b for b in old.get(old_rel, []) if span and span[0] <= place(b)[1] <= span[1]]
    return pick(u, there)


def pick(u, there):
    """Of the old units where u's first line was, the one of u's name (if several, the closest
    in size), or the only one there when it was renamed."""
    named = [b for b in there if b["name"] == u["name"]]
    if not named and len(there) != 1:
        return None
    return min(named or there, key=lambda b: abs(b["loc"] - u["loc"]))


def over(u):
    return [(key, cap, word) for key, cap, word in HARD_CAPS if u[key] > cap]


def judge(u, prev):
    """('new' | 'worse' | 'already', what is over) for a changed unit over a cap."""
    caps = over(u)
    if prev is None:
        return "new", caps
    worse = [c for c in caps if u[c[0]] > max(prev[c[0]], c[1])]
    return ("worse", worse) if worse else ("already", caps)


def describe(u, caps):
    return f"  {u['where']} {u['name']}: " + ", ".join(f"{u[k]} {w} (max {c})" for k, c, w in caps)


def changed_units(changed):
    """The units whose lines changed, and the units of their files at the last commit."""
    units, _ = quality.scan(None if changed is None else set(changed))
    touched = [u for u in units if changes.touches(changed, *place(u), u["last"])]
    diffs = changes.since_head() or {}
    rels = {diffs.get(rel, (rel,))[0] for rel, _ in map(place, touched)}
    return touched, ({} if changed is None else units_at_head(rels))


def report(n, changed, verdicts):
    scope = "since the last commit" if changed is not None else "(no commit yet, so all of them)"
    print(f"{n} function{'' if n == 1 else 's'} changed {scope}")
    headings = {
        "new": "Split or simplify these new functions before moving on:",
        "worse": "These were already over the caps and this change made them worse:",
        "already": "Note: these were already over the caps (not blocking); improve them if the change is about them:",
    }
    for kind, text in headings.items():
        if verdicts[kind]:
            print(text)
            print("\n".join(verdicts[kind]))
    quality.print_unreadable()


def main():
    changed = changes.changed_lines()
    touched, old = changed_units(changed)
    verdicts = {"new": [], "worse": [], "already": []}
    for u in filter(over, touched):
        kind, caps = judge(u, counterpart(u, old))
        verdicts[kind].append(describe(u, caps))
    report(len(touched), changed, verdicts)
    return 1 if verdicts["new"] or verdicts["worse"] or quality.UNREADABLE else 0


if __name__ == "__main__":
    sys.exit(main())
