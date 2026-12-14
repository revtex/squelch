#!/usr/bin/env python3
"""Tracks whether the code is getting better or worse over time (docs/STANDARD.md section 5).

  scripts/trend.py                 compare the code now with the last recorded row
  scripts/trend.py --record 1.2.0  add a row for this release to docs/quality-trend.md

Passing the checks says the code is inside the limits; the trend says which way it is moving.
A measure creeping towards its limit, or one component growing to dominate the code, shows up
here release by release, long before a check fails. Each row holds the lowest band of each
4-star measure (the share of code over it), duplication, how many measures are over their
limit, and the architecture: components, uses between them, the largest component's share of
the code, and problems found.
"""

import datetime
import json
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
TREND = ROOT / "docs" / "quality-trend.md"
# (column, where in the measures, higher is worse)
COLUMNS = [
    ("Code lines", ("quality", "lines"), None),
    ("Size >15", ("quality", "shares", "loc>15"), True),
    ("Complexity >5", ("quality", "shares", "cc>5"), True),
    ("Params >=3", ("quality", "shares", "params>2"), True),
    ("Duplication", ("quality", "shares", "duplication"), True),
    ("Over limits", ("quality", "over"), True),
    ("Components", ("architecture", "components"), None),
    ("Uses", ("architecture", "uses"), None),
    ("Largest component", ("architecture", "largest"), True),
    ("Architecture problems", ("architecture", "problems"), True),
]
HEADER = """# Quality trend

One row per release, added by `scripts/trend.py --record VERSION`. Shares are the percentage of
code in functions over each measure's lowest 4-star band; see docs/STANDARD.md section 5.

| Date | Version | {} |
| --- | --- | {} |
"""


def run(script):
    out = subprocess.run([sys.executable, "-I", str(ROOT / "scripts" / script), "--json"],
                         capture_output=True, text=True, cwd=ROOT)
    return json.loads(out.stdout)


def current():
    """{column: number} for the code as it is now."""
    found = {"quality": run("quality.py"), "architecture": run("architecture.py")}
    values = {}
    for name, where, _ in COLUMNS:
        value = found
        for key in where:
            value = value[key]
        values[name] = len(value) if isinstance(value, list) else value
    return values


def last_row():
    """(version, date, {column: number}) from the last row of the trend file, or None."""
    rows = [x for x in TREND.read_text().splitlines() if x.startswith("| ")] if TREND.exists() else []
    if len(rows) < 2:
        return None
    head = [c.strip() for c in rows[0].strip("|").split("|")]
    cells = [c.strip() for c in rows[-1].strip("|").split("|")]
    if cells == head or set(cells[0]) <= set("- "):
        return None
    row = dict(zip(head, cells, strict=False))
    return row["Version"], row["Date"], {n: float(row[n]) for n, _, _ in COLUMNS if n in row}


def compare(now, before):
    """Lines describing each change since the last row, worse ones marked."""
    lines = []
    for name, _, worse_up in COLUMNS:
        old, new = before.get(name), now[name]
        if old is None or float(new) == old:
            continue
        mark = ""
        if worse_up is not None:
            mark = "  WORSE" if (float(new) > old) == worse_up else "  better"
        lines.append(f"  {name}: {old:g} -> {float(new):g}{mark}")
    return lines


def record(version, now):
    if TREND.exists() and f"| {version} |" in TREND.read_text():
        sys.exit(f"{version} is already recorded in {TREND.relative_to(ROOT)}")
    if not TREND.exists():
        names = [n for n, _, _ in COLUMNS]
        TREND.write_text(HEADER.format(" | ".join(names), " | ".join("---" for _ in names)))
    cells = [datetime.date.today().isoformat(), version] + [f"{now[n]:g}" for n, _, _ in COLUMNS]
    with TREND.open("a") as f:
        f.write("| " + " | ".join(cells) + " |\n")
    print(f"Recorded {version} in {TREND.relative_to(ROOT)}")


def main():
    now = current()
    before = last_row()
    if before:
        changes = compare(now, before[2])
        print(f"Since {before[0]} ({before[1]}):" if changes else f"No change since {before[0]} ({before[1]}).")
        for line in changes:
            print(line)
    else:
        print("No rows recorded yet: " + ", ".join(f"{n} {now[n]:g}" for n, _, _ in COLUMNS))
    if "--record" in sys.argv:
        i = sys.argv.index("--record")
        if i + 1 >= len(sys.argv):
            sys.exit("--record needs the version, e.g. scripts/trend.py --record 1.2.0")
        record(sys.argv[i + 1], now)
    return 0


if __name__ == "__main__":
    sys.exit(main())
