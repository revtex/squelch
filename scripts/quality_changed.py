#!/usr/bin/env python3
"""The per-edit maintainability check (scripts/loop-check.sh): only functions changed since the
last commit, each held to the standard's hard caps (docs/STANDARD.md, "Writing code that
passes"): 30 lines, 10 branch points, 4 parameters.

It ratchets, so it works on a project that is already over the limits:
  - a new function over a cap fails
  - a function that was already over a cap fails only if the change made it worse
  - one that was already over and didn't get worse is listed as a note, not a failure

  scripts/quality_changed.py
"""

import pathlib
import sys
import tempfile

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import changes  # noqa: E402  (beside this file; -I leaves it off the path)
import quality  # noqa: E402
import quality_braces  # noqa: E402

HARD_CAPS = [("loc", 30, "lines"), ("cc", 10, "complexity"), ("params", 4, "parameters")]


def reader_for(path):
    if path.suffix in quality.READERS:
        return quality.READERS[path.suffix]
    return quality_braces.units if path.suffix in quality_braces.EXTENSIONS else None


def units_at_head(rels):
    """{(file, function name): [units]} for the changed files as they were at the last commit.
    Files only lizard reads are left out, so their changed functions count as new."""
    old = {}
    with tempfile.TemporaryDirectory() as tmp:
        for rel in rels:
            text = changes.git("show", f"HEAD:{rel}")
            path = pathlib.Path(tmp, rel)
            reader = reader_for(path)
            if text is None or reader is None:
                continue
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text)
            try:
                found = reader(path, rel)[0]
            except (SyntaxError, ValueError):
                continue
            for u in found:
                old.setdefault((rel, u["name"]), []).append(u)
    return old


def over(u):
    return [(key, cap, word) for key, cap, word in HARD_CAPS if u[key] > cap]


def judge(u, before):
    """('new' | 'worse' | 'already', what is over) for a changed unit over a cap."""
    caps = over(u)
    if not before:
        return "new", caps
    # The old unit of the same name closest in size is taken to be this one.
    prev = min(before, key=lambda b: abs(b["loc"] - u["loc"]))
    worse = [c for c in caps if u[c[0]] > max(prev[c[0]], c[1])]
    return ("worse", worse) if worse else ("already", caps)


def describe(u, caps):
    return f"  {u['where']} {u['name']}: " + ", ".join(f"{u[k]} {w} (max {c})" for k, c, w in caps)


def main():
    changed = changes.changed_lines()
    units, _ = quality.scan(None if changed is None else set(changed))
    touched = []
    for u in units:
        rel, first = u["where"].rsplit(":", 1)
        if changes.touches(changed, rel, int(first), u["last"]):
            touched.append(u)
    old = units_at_head({u["where"].rsplit(":", 1)[0] for u in touched}) if changed is not None else {}
    verdicts = {"new": [], "worse": [], "already": []}
    for u in touched:
        if over(u):
            kind, caps = judge(u, old.get((u["where"].rsplit(":", 1)[0], u["name"])))
            verdicts[kind].append(describe(u, caps))
    n = len(touched)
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
    return 1 if verdicts["new"] or verdicts["worse"] else 0


if __name__ == "__main__":
    sys.exit(main())
