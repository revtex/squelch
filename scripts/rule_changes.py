#!/usr/bin/env python3
"""Lists every change since the last commit that loosens the project's rules (docs/STANDARD.md
section 5), so none can happen quietly. Each one needs the user's OK and a recorded reason.

  scripts/rule_changes.py    list them; always exits 0 (scripts/check.sh prints the list)

What counts as loosening:
  - a dependency added to a component's Depends on in docs/architecture.md
  - a new third-party package (Cargo.toml, package.json, pyproject.toml, requirements*.txt,
    Directory.Packages.props, *.csproj, go.mod, gradle/libs.versions.toml, *.gradle.kts, PowerShell *.psd1),
    a new image (Dockerfile FROM and COPY --from, compose image:) or a new package source (go.mod
    and go.work replace, Cargo.toml [patch], a requirements index): every one is a new party to
    trust with the user's machine; and an npm install script approved in package.json's
    allowScripts (npm approve-scripts)
  - any change to the checks themselves: scripts/, scripts/checks/, the per-edit hook in
    .claude/settings.json, and the allow and exclude lists (licences-allow.txt,
    quality-exclude.txt)
  - any change to lint, format or type-check settings: eslint, tsconfig, prettier, rustfmt,
    clippy, ruff and golangci-lint files, .cargo/ (rustflags), every Gradle build file and
    gradle.properties, PSScriptAnalyzerSettings.psd1, .shellcheckrc, .sqlfluff, sqlc.yaml,
    .hadolint.yaml, .editorconfig, Directory.Build.props/targets, global.json and analyzer rule
    sets, the lint sections of Cargo.toml and pyproject.toml, and the warning and analyzer
    settings of .csproj and other MSBuild files (added or removed)
  - a path added to a checker's ignore file (.prettierignore, .eslintignore, .sqlfluffignore...)
  - a suppression added in code: #[allow(...)], # noqa, # type: ignore, eslint-disable,
    @ts-ignore, #pragma warning disable, [SuppressMessage], <NoWarn>, //nolint, #nosec and the like
Not every one is wrong, but none goes in without the user knowing.
"""

import pathlib
import re
import subprocess
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import architecture
import rule_changes_packages as packages

ROOT = architecture.ROOT
GUARDED_PATHS = ["scripts/*", "scripts/checks/*", ".claude/settings.json", "gradle/wrapper/*",
                 ".gitea/workflows/*", ".github/workflows/*", ".gitea/requirements/*", ".cargo/*", "*/.cargo/*"]
GUARDED_NAMES = [".npmrc", "eslint.config.*", ".eslintrc*", "tsconfig*.json", ".prettierrc*", "rustfmt.toml",
                 ".rustfmt.toml", "clippy.toml", ".clippy.toml", "ruff.toml", ".ruff.toml", "setup.cfg",
                 ".editorconfig", "Directory.Build.props", "Directory.Build.targets", "global.json",
                 "*.ruleset", ".globalconfig", ".golangci.yml", ".golangci.yaml", ".golangci.toml",
                 ".golangci.json", "staticcheck.conf", "PSScriptAnalyzerSettings.psd1", ".shellcheckrc",
                 ".sqlfluff", "sqlc.yaml", ".hadolint.yaml", ".hadolint.yml", "*.gradle.kts", "*.gradle",
                 "gradle.properties", "osv-scanner.toml", "deny.toml"]
# Files that list paths a checker skips (.gitignore and .dockerignore aren't about checks).
IGNORE_FILES = [".prettierignore", ".eslintignore", ".stylelintignore", ".sqlfluffignore", ".markdownlintignore",
                ".semgrepignore", ".trivyignore*", ".gitleaksignore", ".codespellignore"]
LINT_SECTIONS = {"Cargo.toml": r"(workspace\.)?lints",
                 "pyproject.toml": r"tool\.(ruff|mypy|pyright|basedpyright|pytest|pylint|coverage|bandit)"}
# MSBuild files hold other things too, so only the lines setting warnings and analyzers count.
SETTING_FILES = ["*.csproj", "*.fsproj", "*.vbproj", "*.props", "*.targets"]
MSBUILD_SETTING = re.compile(
    r"<((?:MSBuild|CodeAnalysis)?TreatWarningsAsErrors|WarningsAsErrors|WarningsNotAsErrors|WarningLevel"
    r"|AnalysisLevel\w*|AnalysisMode\w*|EnableNETAnalyzers|EnforceCodeStyleInBuild|RunAnalyzers\w*|Nullable"
    r"|CodeAnalysisRuleSet|NuGetAudit\w*|RestoreLockedMode|RestorePackagesWithLockFile)\b"
)
SUPPRESSION = re.compile(
    r"#!?\[\s*(?:cfg_attr\s*\(.*)?\b(?:allow|expect)\s*\(|rustfmt::skip"
    r"|\bnoqa\b|(?:type|pyright):\s*ignore|pyright:\s*(?:basic|report\w+\s*=\s*(?:false|none))"
    r"|mypy:\s*(?:ignore-errors|disable-error-code)|pylint:\s*disable|#\s*nosec\b|\bfmt:\s*(?:off|skip)\b"
    r"|eslint-disable|@ts-(?:ignore|expect-error|nocheck)|svelte-ignore|prettier-ignore|biome-ignore"
    r"|deno-lint-ignore|stylelint-disable|markdownlint-disable"
    r"|\bNOLINT|//\s*nolint\b|//\s*lint:(?:ignore|file-ignore)"
    r"|@Suppress\w*|\bNOSONAR\b|\bNOPMD\b|CHECKSTYLE:\s*OFF"
    r"|#pragma\s+warning\s+disable|SuppressMessage(?:Attribute)?\s*\(|<NoWarn>|\bNoWarn\s*=\s*\""
    r"|dotnet_diagnostic\.\S+\.severity\s*=\s*(?:none|silent)"
    r"|clang-format\s+off|shellcheck\s+disable|hadolint\s+ignore|zizmor:\s*ignore"
)
DOCS = (".md", ".txt", ".rst", ".adoc")  # docs may name a suppression without adding one


def git(*args):
    command = ["git", "-c", "core.quotePath=false", "--literal-pathspecs", "-C", str(ROOT), *args]
    out = subprocess.run(command, check=False, capture_output=True, text=True, encoding="utf-8", errors="replace")
    return out.stdout if out.returncode == 0 else None


def changed_files():
    """Files changed since the last commit, staged or not, plus new untracked files, as paths
    relative to the project (-z: names with spaces or accents come out as they are)."""
    tracked = git("diff", "--name-only", "--relative", "-z", "HEAD") or ""
    untracked = git("ls-files", "--others", "--exclude-standard", "-z") or ""
    return sorted(set(tracked.split("\0") + untracked.split("\0")) - {""})


def before(rel):
    """The file's text at the last commit ("" if it is new)."""
    return git("show", f"HEAD:./{rel}") or ""


def now(rel):
    path = ROOT / rel
    return path.read_text(errors="replace") if path.is_file() else ""


def name_of(rel):
    return rel.rsplit("/", 1)[-1]


def guarded(rel):
    return packages.matches(rel, GUARDED_PATHS) or packages.matches(name_of(rel), GUARDED_NAMES)


def sections(text, pattern):
    """The text of every TOML section whose name matches pattern."""
    keep, out = False, []
    for line in text.splitlines():
        if line.startswith("["):
            keep = re.match(rf"\[{pattern}[\].]", line) is not None
        if keep:
            out.append(line)
    return "\n".join(out)


def added_dependencies(rel):
    try:
        old = architecture.parse_table(before(rel)) or {}
        new = architecture.parse_table(now(rel)) or {}
    except architecture.TableError as error:
        return [f"{rel}: {error}"]
    return [f"{rel}: {name} may now use {dep}" for name, comp in new.items()
            for dep in comp["deps"] if dep not in old.get(name, {}).get("deps", [])]


def parse_diff(diff):
    """(sign, line number, text) for each + and - line of a one-file `git diff -U0`; a removed
    line has its number at the last commit. Lines before the first hunk are headers."""
    found, numbers = [], {}
    for line in diff.split("\n"):
        hunk = re.match(r"@@ -(\d+)\S* \+(\d+)", line)
        if hunk:
            numbers = {"-": int(hunk.group(1)), "+": int(hunk.group(2))}
        elif numbers and line[:1] in numbers:
            found.append((line[0], numbers[line[0]], line[1:]))
            numbers[line[0]] += 1
    return found


def diff_lines(rel):
    """parse_diff for rel since the last commit; every line of a new, untracked file is added."""
    diff = git("diff", "-U0", "--no-color", "--no-ext-diff", "HEAD", "--", rel)
    if diff is None or not diff and not before(rel):
        return [("+", n, text) for n, text in enumerate(now(rel).removesuffix("\n").split("\n"), 1)]
    return parse_diff(diff)


def added_lines(rel):
    """(line number, text) for each line added to rel since the last commit."""
    return [(n, text) for sign, n, text in diff_lines(rel) if sign == "+"]


def ignored_entries(rel):
    """Paths added to a checker's ignore file."""
    return [f"{rel}:{n}: now left out of the checks: {text.strip()[:80]}" for n, text in added_lines(rel)
            if text.strip() and not text.lstrip().startswith("#")]


def msbuild_settings(rel):
    """Warning and analyzer settings added, changed or removed in an MSBuild file."""
    changed = [(sign, n, text.strip()[:80], m.group(1)) for sign, n, text in diff_lines(rel)
               for m in [MSBUILD_SETTING.search(text)] if m]
    added = {name for sign, _, _, name in changed if sign == "+"}
    return [setting_message(rel, c) for c in changed if c[0] == "+" or c[3] not in added]


def setting_message(rel, change):
    sign, n, text, _ = change
    return f"{rel}:{n}: build setting changed: {text}" if sign == "+" else f"{rel}: build setting removed: {text}"


def line_findings(rel):
    """Lines that loosen a rule: ignore-file entries, MSBuild settings and suppressions."""
    name = name_of(rel)
    if packages.matches(name, IGNORE_FILES):
        return ignored_entries(rel)
    found = msbuild_settings(rel) if packages.matches(name, SETTING_FILES) else []
    if name.endswith(DOCS):
        return found
    return found + [f"{rel}:{n}: suppression added: {text.strip()[:80]}"
                    for n, text in added_lines(rel) if SUPPRESSION.search(text)]


def findings(rel):
    if rel == "docs/architecture.md":
        return added_dependencies(rel)
    found = packages.new_packages(rel, (before(rel), now(rel)))
    if guarded(rel):
        return [f"{rel}: a check, its settings or an allow list changed"] + found
    lint = LINT_SECTIONS.get(name_of(rel))
    if lint and sections(before(rel), lint) != sections(now(rel), lint):
        found.append(f"{rel}: lint settings changed")
    return found + line_findings(rel)


def main():
    if git("rev-parse", "--verify", "HEAD") is None:
        print("No commit to compare with yet, so rule changes can't be listed.")
        return 0
    found = [f for rel in changed_files() for f in findings(rel)]
    if not found:
        print("No rules loosened since the last commit.")
        return 0
    print("These changes loosen the project's rules. Each needs the user's OK, with the reason")
    print("in the commit message (and under Decisions in docs/architecture.md for a new dependency):")
    for line in found:
        print(f"  {line}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
