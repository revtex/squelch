#!/usr/bin/env python3
"""Checks CHANGELOG.md against Keep a Changelog 1.1.0 (docs/STANDARD.md section 4).

  - It starts with "# Changelog", and "## [Unreleased]" is the first section.
  - Each release is "## [1.2.3] - YYYY-MM-DD", optionally followed by " [YANKED]".
  - Releases run newest first: versions go down, dates never go up, none is in the future.
  - Changes sit under the six types, each at most once per release and none left empty:
    Added, Changed, Deprecated, Removed, Fixed, Security.
  - Once the file has link references ([1.2.3]: url), every section has one.

It can't tell whether a change was left out: keeping the file complete is the agent's job.
"""

import datetime
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
TYPES = ["Added", "Changed", "Deprecated", "Removed", "Fixed", "Security"]
RELEASE = re.compile(r"^## \[(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?\] - (\d{4}-\d{2}-\d{2})( \[YANKED\])?$")
LINK = re.compile(r"^\[([^\]]+)\]:\s*\S+")


def sections(lines):
    """[(line number, "## ..." heading, [(line number, line), ...])] for each version section."""
    found = []
    for n, line in enumerate(lines, 1):
        if line.startswith("## "):
            found.append((n, line.rstrip(), []))
        elif found:
            found[-1][2].append((n, line.rstrip()))
    return found


def release_key(match):
    """Sort key in SemVer order: version numbers, then a pre-release before its release."""
    major, minor, patch, pre = match.group(1, 2, 3, 4)
    return (int(major), int(minor), int(patch), pre is None, pre_release_key(pre or "-"))


def pre_release_key(pre):
    """SemVer pre-release order: dot-separated parts compared one by one, numbers by value and
    below words, and fewer parts first when the rest are equal (rc.2 < rc.10 < rc.10.1)."""
    return [(0, int(part), "") if part.isdigit() else (1, 0, part) for part in pre[1:].split(".")]


def body_errors(n, heading, body):
    headings, filled = contents(body)
    first = {}
    for m, kind in headings:
        first.setdefault(kind, m)
    empty = [f"line {m}: '{t}' under {heading} is empty" for t, m in first.items() if t in TYPES and t not in filled]
    return heading_errors(headings, heading) + empty


def contents(body):
    """(line number, type) for each ### heading in a section, and the types with entries under them."""
    headings, filled, current = [], set(), None
    for m, line in body:
        if line.startswith("### "):
            current = line[4:].strip()
            headings.append((m, current))
        elif current and line.strip() and not LINK.match(line):
            filled.add(current)
    return headings, filled


def heading_errors(headings, heading):
    errors, seen = [], set()
    for m, kind in headings:
        if kind not in TYPES:
            errors.append(f"line {m}: '{kind}' isn't a change type ({', '.join(TYPES)})")
        elif kind in seen:
            errors.append(f"line {m}: '{kind}' appears twice under {heading}")
        seen.add(kind)
    return errors


def release_errors(found, today):
    """Format, order and date errors for the release headings after Unreleased."""
    errors, previous = [], None
    for n, heading, _ in found:
        match = RELEASE.match(heading)
        if not match:
            errors.append(f"line {n}: '{heading}' should look like '## [1.2.3] - 2026-01-31'")
            continue
        try:
            day = datetime.date.fromisoformat(match.group(5))
        except ValueError:
            errors.append(f"line {n}: {match.group(5)} isn't a real date")
            continue
        if day > today:
            errors.append(f"line {n}: {day} is in the future")
        if previous and (release_key(match) >= release_key(previous[0]) or day > previous[1]):
            errors.append(f"line {n}: releases must run newest first (version down, date not up)")
        previous = (match, day)
    return errors


def link_errors(lines, found):
    links = {m.group(1).lower() for m in map(LINK.match, lines) if m}
    if not links:
        return []
    names = [re.match(r"^## \[([^\]]+)\]", h) for _, h, _ in found]
    return [f"no link reference for [{m.group(1)}]" for m in names if m and m.group(1).lower() not in links]


def check(text, today):
    lines = text.splitlines()
    if not lines or lines[0].strip() != "# Changelog":
        return ["the first line must be '# Changelog'"]
    found = sections(lines)
    if not found or found[0][1] != "## [Unreleased]":
        return ["the first section must be '## [Unreleased]'"]
    errors = release_errors(found[1:], today)
    for n, heading, body in found:
        errors += body_errors(n, heading, body)
    return errors + link_errors(lines, found)


def main():
    path = ROOT / "CHANGELOG.md"
    if not path.exists():
        print("CHANGELOG.md is missing: start it from the Keep a Changelog layout (docs/STANDARD.md).")
        return 1
    errors = check(path.read_text(), datetime.date.today())
    for error in errors:
        print(f"CHANGELOG.md {error}")
    if not errors:
        print("CHANGELOG.md follows Keep a Changelog")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
