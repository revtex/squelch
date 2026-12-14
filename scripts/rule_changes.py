#!/usr/bin/env python3
"""Lists every change since the last commit that loosens the project's rules (docs/STANDARD.md
section 5), so none can happen quietly. Each one needs the user's OK and a recorded reason.

  scripts/rule_changes.py    list them; always exits 0 (scripts/check.sh prints the list)

What counts as loosening:
  - a dependency added to a component's Depends on in docs/architecture.md
  - a new third-party package (Cargo.toml, package.json, pyproject.toml, requirements*.txt,
    Directory.Packages.props, *.csproj, go.mod, gradle/libs.versions.toml, *.gradle.kts, PowerShell *.psd1,
    Dockerfile base images):
    every one is a new party to trust with the user's machine; and an npm install script
    approved in package.json's allowScripts (npm approve-scripts)
  - any change to the checks themselves: scripts/, scripts/checks/, the per-edit hook in
    .claude/settings.json, and the allow and exclude lists (licences-allow.txt,
    quality-exclude.txt)
  - any change to lint, format or type-check settings: eslint, tsconfig, prettier, rustfmt,
    clippy, ruff and golangci-lint files, the root Gradle build and settings, PSScriptAnalyzerSettings.psd1, .shellcheckrc, .sqlfluff,
    sqlc.yaml, .hadolint.yaml, .editorconfig, Directory.Build.props/targets,
    global.json and analyzer rule sets, and the lint sections of Cargo.toml and pyproject.toml
  - a suppression added in code: #[allow(...)], # noqa, # type: ignore, eslint-disable,
    @ts-ignore, #pragma warning disable, [SuppressMessage], <NoWarn>, //nolint, #nosec and the like
Not every one is wrong, but none goes in without the user knowing.
"""

import fnmatch
import json
import pathlib
import re
import subprocess
import sys
import tomllib

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import architecture  # noqa: E402

ROOT = architecture.ROOT
GUARDED_PATHS = ["scripts/*", "scripts/checks/*", ".claude/settings.json", "build.gradle.kts", "settings.gradle.kts",
                 "gradle.properties", "gradle/wrapper/*", ".gitea/workflows/*", ".github/workflows/*"]
GUARDED_NAMES = [".npmrc", "eslint.config.*", ".eslintrc*", "tsconfig*.json", ".prettierrc*", "rustfmt.toml",
                 ".rustfmt.toml", "clippy.toml", ".clippy.toml", "ruff.toml", ".ruff.toml", "setup.cfg",
                 ".editorconfig", "Directory.Build.props", "Directory.Build.targets", "global.json",
                 "*.ruleset", ".globalconfig", ".golangci.yml", ".golangci.yaml", ".golangci.toml",
                 ".golangci.json", "staticcheck.conf", "PSScriptAnalyzerSettings.psd1", ".shellcheckrc", ".sqlfluff", "sqlc.yaml", ".hadolint.yaml", ".hadolint.yml"]
LINT_SECTIONS = {"Cargo.toml": r"(workspace\.)?lints", "pyproject.toml": r"tool\.(ruff|mypy|pytest|pylint)"}
SUPPRESSION = re.compile(
    r"#!?\[(allow|expect)\(|\bnoqa\b|type:\s*ignore|eslint-disable|@ts-(ignore|expect-error|nocheck)"
    r"|svelte-ignore|pylint:\s*disable|\bNOLINT|@SuppressWarnings|//\s*nolint|prettier-ignore|rustfmt::skip"
    r"|#pragma\s+warning\s+disable|SuppressMessage(Attribute)?\(|<NoWarn>|//\s*lint:(ignore|file-ignore)|#nosec|shellcheck\s+disable|hadolint\s+ignore|zizmor:\s*ignore|dotnet_diagnostic\.\S+\.severity\s*=\s*(none|silent)"
)


def git(*args):
    out = subprocess.run(["git", "-C", str(ROOT), *args], capture_output=True, text=True)
    return out.stdout if out.returncode == 0 else None


def changed_files():
    """Files changed since the last commit, staged or not, plus new untracked files."""
    tracked = git("diff", "--name-only", "HEAD") or ""
    untracked = git("ls-files", "--others", "--exclude-standard") or ""
    return sorted(set(tracked.split("\n") + untracked.split("\n")) - {""})


def before(rel):
    """The file's text at the last commit ("" if it is new)."""
    return git("show", f"HEAD:{rel}") or ""


def now(rel):
    path = ROOT / rel
    return path.read_text(errors="replace") if path.is_file() else ""


def guarded(rel):
    name = rel.rsplit("/", 1)[-1]
    return any(fnmatch.fnmatch(rel, p) for p in GUARDED_PATHS) or any(fnmatch.fnmatch(name, p) for p in GUARDED_NAMES)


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
    old = architecture.parse_table(before(rel)) or {}
    new = architecture.parse_table(now(rel)) or {}
    return [f"{rel}: {name} may now use {dep}" for name, comp in new.items()
            for dep in comp["deps"] if dep not in old.get(name, {}).get("deps", [])]


def added_lines(rel):
    """(line number, text) for each line added to rel since the last commit."""
    diff = git("diff", "-U0", "HEAD", "--", rel)
    if diff is None or not diff and not before(rel):  # new, untracked file: every line is new
        return list(enumerate(now(rel).splitlines(), 1))
    found, number = [], 0
    for line in diff.splitlines():
        hunk = re.match(r"@@ -\S+ \+(\d+)", line)
        if hunk:
            number = int(hunk.group(1))
        elif line.startswith("+") and not line.startswith("+++"):
            found.append((number, line[1:]))
            number += 1
    return found


def requirement_names(items):
    return {re.match(r"[A-Za-z0-9._-]+", r.strip()).group(0).lower() for r in items
            if r.strip() and not r.strip().startswith(("#", "-"))}


def cargo_packages(text):
    data = tomllib.loads(text) if text else {}
    tables = [data, data.get("workspace", {})] + list(data.get("target", {}).values())
    kinds = ("dependencies", "dev-dependencies", "build-dependencies")
    local = lambda spec: isinstance(spec, dict) and ("path" in spec or "workspace" in spec)  # noqa: E731
    return {name for t in tables for kind in kinds for name, spec in t.get(kind, {}).items() if not local(spec)}


def npm_packages(text):
    data = json.loads(text) if text else {}
    kinds = ("dependencies", "devDependencies", "optionalDependencies", "peerDependencies")
    local = ("file:", "link:", "workspace:")
    return {name for kind in kinds for name, spec in data.get(kind, {}).items() if not str(spec).startswith(local)}


def python_packages(text):
    data = tomllib.loads(text) if text else {}
    project = data.get("project", {})
    lists = [project.get("dependencies", [])] + list(project.get("optional-dependencies", {}).values())
    lists += list(data.get("dependency-groups", {}).values())
    return requirement_names(r for group in lists for r in group if isinstance(r, str))


def npm_scripts_allowed(text):
    """Entries of package.json's allowScripts that let a dependency run its install scripts."""
    allowed = json.loads(text).get("allowScripts", {}) if text else {}
    if isinstance(allowed, list):
        return set(allowed)
    return {name for name, ok in allowed.items() if ok is not False}


def nuget_packages(text):
    """Packages a Directory.Packages.props or .csproj lists (PackageVersion, PackageReference)."""
    pattern = r'<Package(?:Version|Reference)\s+(?:Include|Update)="([^"]+)"'
    return {name.lower() for name in re.findall(pattern, text or "")}


def go_packages(text):
    """Modules go.mod requires (single lines and require blocks)."""
    blocks = re.findall(r"(?ms)^require\s*\((.*?)^\)", text or "")
    singles = re.findall(r"(?m)^require\s+([^\s(]+)", text or "")
    listed = [line.split()[0] for block in blocks for line in block.splitlines()
              if line.strip() and not line.strip().startswith("//")]
    return set(singles + listed)


def gradle_packages(text):
    """Libraries and plugins a version catalog lists, or coordinates a build file names directly."""
    if not text:
        return set()
    if "[libraries]" in text or "[plugins]" in text:
        data = tomllib.loads(text)
        found = {str(v.get("module") or v.get("group", "") + ":" + v.get("name", "")) if isinstance(v, dict)
                 else str(v).rsplit(":", 1)[0] for v in data.get("libraries", {}).values()}
        return found | {str(v.get("id") if isinstance(v, dict) else v).split(":")[0]
                        for v in data.get("plugins", {}).values()}
    return set(re.findall(r'"([\w.-]+:[\w.-]+)(?::[^"]*)?"', text))


def powershell_modules(text):
    """Modules a PowerShell manifest's RequiredModules lists, by name."""
    block = re.search(r"(?ism)RequiredModules\s*=\s*@\((.*?)\)\s*$", text or "")
    if not block:
        return set()
    named = re.findall(r"(?i)ModuleName\s*=\s*['\"]([^'\"]+)", block.group(1))
    bare = re.findall(r"(?m)^\s*['\"]([\w.-]+)['\"]\s*,?\s*$", block.group(1))
    return set(named) | set(bare)


def base_images(text):
    """The images a Dockerfile builds from, without tag or digest (a stage name isn't one)."""
    stages, images = set(), set()
    for image, stage in re.findall(r"(?im)^\s*FROM\s+(?:--\S+\s+)*(\S+)(?:\s+AS\s+(\S+))?", text or ""):
        name = image.split("@")[0]
        if ":" in name.rsplit("/", 1)[-1]:  # a tag, not a registry's port
            name = name.rsplit(":", 1)[0]
        if name.lower() not in stages and name != "scratch":
            images.add(name)
        stages.add(stage.lower())
    return images


MANIFESTS = {"Cargo.toml": cargo_packages, "package.json": npm_packages, "pyproject.toml": python_packages,
             "Directory.Packages.props": nuget_packages, "go.mod": go_packages,
             "libs.versions.toml": gradle_packages,
             "Dockerfile": base_images}


def new_packages(rel):
    """Third-party packages a manifest lists now that it didn't at the last commit."""
    name = rel.rsplit("/", 1)[-1]
    reader = MANIFESTS.get(name)
    if reader is None and name.endswith(".psd1") and name != "PSScriptAnalyzerSettings.psd1":
        reader = powershell_modules
    if reader is None and name.endswith(".gradle.kts"):
        reader = gradle_packages
    if reader is None and name.endswith(".csproj"):
        reader = nuget_packages
    if reader is None and fnmatch.fnmatch(name, "requirements*.txt"):
        reader = lambda text: requirement_names(text.splitlines())  # noqa: E731
    if reader is None:
        return []
    try:
        added = reader(now(rel)) - reader(before(rel))
    except (tomllib.TOMLDecodeError, json.JSONDecodeError):
        return [f"{rel}: can't be read, so new packages can't be listed"]
    found = [f"{rel}: new package {p}: a new party to trust" for p in sorted(added)]
    if name == "package.json":
        scripts = npm_scripts_allowed(now(rel)) - npm_scripts_allowed(before(rel))
        found += [f"{rel}: install scripts allowed for {p}" for p in sorted(scripts)]
    return found


def findings(rel):
    name = rel.rsplit("/", 1)[-1]
    if rel == "docs/architecture.md":
        return added_dependencies(rel)
    if guarded(rel):
        return [f"{rel}: a check, its settings or an allow list changed"]
    found = new_packages(rel)
    if name in LINT_SECTIONS and sections(before(rel), LINT_SECTIONS[name]) != sections(now(rel), LINT_SECTIONS[name]):
        found.append(f"{rel}: lint settings changed")
    if rel.endswith((".md", ".txt")):  # docs may name a suppression without adding one
        return found
    return found + [f"{rel}:{n}: suppression added: {text.strip()[:80]}"
                    for n, text in added_lines(rel) if SUPPRESSION.search(text)]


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
