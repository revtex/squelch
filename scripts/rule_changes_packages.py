"""Reads the third-party packages, images and package sources a manifest names, for
scripts/rule_changes.py. Every reader takes a file's text ("" for none) and returns a set of
names; new_packages() compares a file's text at the last commit with its text now.
"""

import fnmatch
import json
import re
import tomllib

NEW = "new package {}: a new party to trust"
IMAGE = "new image {}: a new party to trust"
SOURCE = "packages now come from {}: a new package source"


def requirement_names(items):
    """Package names in requirement lines (options, comments and blank lines left out)."""
    names = (re.match(r"[A-Za-z0-9._-]*", r.strip()).group(0) for r in items
             if r.strip() and not r.strip().startswith(("#", "-")))
    return {name.lower() for name in names if name}


def requirements_packages(text):
    return requirement_names((text or "").splitlines())


def requirements_sources(text):
    """Package indexes and link pages a requirements file adds (--index-url, -f and the like)."""
    option = r"(?m)^\s*(?:--(?:extra-)?index-url|-i|--find-links|-f|--trusted-host)[\s=]+(\S+)"
    return set(re.findall(option, text or ""))


def local(spec):
    """Whether a Cargo dependency is part of this project (a path or the workspace's own)."""
    return isinstance(spec, dict) and ("path" in spec or "workspace" in spec)


def cargo_packages(text):
    data = tomllib.loads(text) if text else {}
    tables = [data, data.get("workspace", {})] + list(data.get("target", {}).values())
    kinds = ("dependencies", "dev-dependencies", "build-dependencies")
    return {name for t in tables for kind in kinds for name, spec in t.get(kind, {}).items() if not local(spec)}


def cargo_sources(text):
    """Crates Cargo.toml's [patch] and [replace] tables take from somewhere else."""
    data = tomllib.loads(text) if text else {}
    patched = {f"{name} (patch for {registry})" for registry, table in data.get("patch", {}).items()
               for name in table}
    return patched | {f"{name} (replace)" for name in data.get("replace", {})}


def npm_packages(text):
    data = json.loads(text) if text else {}
    kinds = ("dependencies", "devDependencies", "optionalDependencies", "peerDependencies")
    own = ("file:", "link:", "workspace:")
    return {name for kind in kinds for name, spec in data.get(kind, {}).items() if not str(spec).startswith(own)}


def npm_scripts_allowed(text):
    """Entries of package.json's allowScripts that let a dependency run its install scripts."""
    allowed = json.loads(text).get("allowScripts", {}) if text else {}
    if isinstance(allowed, list):
        return set(allowed)
    return {name for name, ok in allowed.items() if ok is not False}


def python_packages(text):
    data = tomllib.loads(text) if text else {}
    project = data.get("project", {})
    lists = [project.get("dependencies", [])] + list(project.get("optional-dependencies", {}).values())
    lists += list(data.get("dependency-groups", {}).values())
    return requirement_names(r for group in lists for r in group if isinstance(r, str))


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


def go_sources(text):
    """go.mod and go.work replace directives, as "module => replacement" (versions left out)."""
    blocks = re.findall(r"(?ms)^replace\s*\((.*?)^\)", text or "")
    lines = re.findall(r"(?m)^replace\s+([^(\n].*)$", text or "")
    lines += [line for block in blocks for line in block.splitlines()]
    found = set()
    for line in (raw.split("//")[0] for raw in lines):
        old, arrow, new = line.partition("=>")
        if arrow:
            found.add(f"{old.split()[0]} => {new.split()[0]}")
    return found


def gradle_packages(text):
    """Libraries and plugins a version catalog lists, or coordinates a build file names directly."""
    if "[libraries]" in (text or "") or "[plugins]" in (text or ""):
        return catalog_packages(text)
    return {m.group(2) for m in re.finditer(r"""(["'])([\w.-]+:[\w.-]+)(?::[^"']*)?\1""", text or "")}


def catalog_packages(text):
    """Libraries and plugins a Gradle version catalog (libs.versions.toml) lists."""
    data = tomllib.loads(text)
    found = {str(v.get("module") or v.get("group", "") + ":" + v.get("name", "")) if isinstance(v, dict)
             else str(v).rsplit(":", 1)[0] for v in data.get("libraries", {}).values()}
    return found | {str(v.get("id") if isinstance(v, dict) else v).split(":")[0]
                    for v in data.get("plugins", {}).values()}


def powershell_modules(text):
    """Modules a PowerShell manifest's RequiredModules lists, by name."""
    block = re.search(r"(?ism)RequiredModules\s*=\s*@\((.*?)\)\s*$", text or "")
    if not block:
        return set()
    named = re.findall(r"(?i)ModuleName\s*=\s*['\"]([^'\"]+)", block.group(1))
    bare = re.findall(r"(?m)^\s*['\"]([\w.-]+)['\"]\s*,?\s*$", block.group(1))
    return set(named) | set(bare)


def image_name(image):
    """An image reference without its tag or digest (a registry's port stays)."""
    name = image.split("@")[0]
    if ":" in name.rsplit("/", 1)[-1]:
        name = name.rsplit(":", 1)[0]
    return name


def base_images(text):
    """The images a Dockerfile builds from or copies out of (a stage name isn't one)."""
    stages, images = set(), set()
    for image, stage in re.findall(r"(?im)^\s*FROM\s+(?:--\S+\s+)*(\S+)(?:\s+AS\s+(\S+))?", text or ""):
        if image.lower() not in stages and image != "scratch":
            images.add(image_name(image))
        stages.add(stage.lower())
    copied = re.findall(r"(?im)^\s*(?:COPY|RUN)\s.*?--(?:mount=\S*?)?from=([^\s,]+)", text or "")
    return images | {image_name(c) for c in copied if c.lower() not in stages and not c.isdigit()}


def compose_services(text):
    """The text of each service in a compose file, found by its indentation under services:."""
    lines = (text or "").splitlines()
    start = next((i + 1 for i, line in enumerate(lines) if re.match(r"services:\s*(#.*)?$", line)), len(lines))
    body = [x for x in lines[start:] if x.strip() and not x.lstrip().startswith("#")]
    end = next((i for i, x in enumerate(body) if not x[:1].isspace()), len(body))
    return indented_blocks(body[:end])


def indent(line):
    return len(line) - len(line.lstrip())


def indented_blocks(lines):
    """Lines grouped into blocks, each starting at a line as indented as the first one."""
    blocks = []
    for line in lines:
        if indent(line) == indent(lines[0]):
            blocks.append("")
        blocks[-1] += line + "\n"
    return blocks


def compose_images(text):
    """Images compose services pull (a service that builds its image doesn't pull it)."""
    images = set()
    for block in compose_services(text):
        image = re.search(r"(?m)^\s+image:\s*['\"]?([^'\"\s#]+)", block)
        if image and not re.search(r"(?m)^\s+build:", block):
            images.add(image_name(image.group(1)))
    return images


DOCKERFILES = ["Dockerfile", "Containerfile", "Dockerfile.*", "Containerfile.*", "*.Dockerfile", "*.dockerfile"]
COMPOSE = ["compose.yaml", "compose.yml", "compose.*.yaml", "compose.*.yml", "docker-compose*.yaml",
           "docker-compose*.yml"]
# (file name patterns, reader, message): every name a reader finds now and not before is listed.
READERS = [
    (["Cargo.toml"], cargo_packages, NEW), (["Cargo.toml"], cargo_sources, SOURCE),
    (["package.json"], npm_packages, NEW), (["package.json"], npm_scripts_allowed, "install scripts allowed for {}"),
    (["pyproject.toml"], python_packages, NEW), (["requirements*.txt"], requirements_packages, NEW),
    (["requirements*.txt"], requirements_sources, SOURCE),
    (["Directory.Packages.props", "*.csproj", "*.fsproj", "*.vbproj"], nuget_packages, NEW),
    (["go.mod"], go_packages, NEW), (["go.mod", "go.work"], go_sources, SOURCE),
    (["libs.versions.toml", "*.versions.toml", "*.gradle.kts", "*.gradle"], gradle_packages, NEW),
    (["*.psd1"], powershell_modules, NEW), (DOCKERFILES, base_images, IMAGE), (COMPOSE, compose_images, IMAGE),
]
NOT_MANIFESTS = ["PSScriptAnalyzerSettings.psd1", "*ignore"]


def matches(name, patterns):
    return any(fnmatch.fnmatchcase(name, p) for p in patterns)


def added(rel, entry, texts):
    """Messages for the names a READERS entry finds in the new text but not the old."""
    (_, reader, message), (old, new) = entry, texts
    try:
        names = reader(new) - reader(old)
    except (tomllib.TOMLDecodeError, json.JSONDecodeError, AttributeError):
        return [f"{rel}: can't be read, so new packages can't be listed"]
    return [f"{rel}: " + message.format(n) for n in sorted(names)]


def new_packages(rel, texts):
    """Packages, images and sources a manifest names now that it didn't at the last commit.
    texts is (text at the last commit, text now)."""
    name = rel.rsplit("/", 1)[-1]
    if matches(name, NOT_MANIFESTS):
        return []
    found = [m for entry in READERS if matches(name, entry[0]) for m in added(rel, entry, texts)]
    return list(dict.fromkeys(found))
