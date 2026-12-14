#!/usr/bin/env python3
"""Checks that every dependency's licence is on the allowed list (docs/STANDARD.md section 5).

  scripts/licences.py cargo        Rust: every package `cargo metadata` lists, workspace excluded
  scripts/licences.py npm DIR      npm: the packages in DIR/package-lock.json that ship (not dev)
  scripts/licences.py python [DIR] Python: DIR/pyproject.toml's dependencies and theirs (DIR
                                   defaults to the project), as installed for the Python running
                                   this script (run it with .venv's)
  scripts/licences.py nuget        .NET: every package the projects in src/ restore, as recorded
                                   in their packages.lock.json (test projects in tests/ excluded),
                                   read from the local NuGet cache (run dotnet restore first)
  scripts/licences.py gradle       Java: every package a project's gradle.lockfile lists for its
                                   runtimeClasspath (test and tool packages excluded), its licence
                                   read from the POM in Gradle's cache (run the build first)
  scripts/licences.py powershell   PowerShell: every module a manifest's RequiredModules lists
                                   (pinned and installed), its licence read from the module's
                                   LICENSE file, or its LicenseUri
  scripts/licences.py go           Go: every module the program's packages import (test-only
                                   modules excluded), identified from its LICENSE file in the
                                   module cache (run go mod download first)

Allowed by default: permissive licences (ALLOWED below). A project adds to them in
scripts/licences-allow.txt, one entry a line, each with a comment saying why:
  LGPL-3.0-only          # allow a licence everywhere
  package some-name      # accept one package whatever its licence says
A licence a package doesn't state counts as not allowed.
"""

import json
import os
import pathlib
import re
import subprocess
import sys

ALLOWED = {
    "0BSD", "Apache-2.0", "BlueOak-1.0.0", "BSD-2-Clause", "BSD-3-Clause", "BSL-1.0", "CC0-1.0",
    "CC-BY-4.0", "ISC", "MIT", "MIT-0", "MPL-2.0", "OFL-1.1", "PSF-2.0", "Python-2.0", "Unicode-3.0",
    "Unicode-DFS-2016", "Unlicense", "Zlib",
}
# Python packages often name their licence only by trove classifier.
CLASSIFIERS = {
    "Apache Software License": "Apache-2.0", "BSD License": "BSD-3-Clause", "ISC License (ISCL)": "ISC",
    "MIT License": "MIT", "MIT No Attribution License (MIT-0)": "MIT-0",
    "Mozilla Public License 2.0 (MPL 2.0)": "MPL-2.0", "Python Software Foundation License": "PSF-2.0",
    "The Unlicense (Unlicense)": "Unlicense", "zlib/libpng License": "Zlib",
}
ROOT = pathlib.Path(os.environ.get("PROJECT_ROOT") or pathlib.Path(__file__).parent.parent).resolve()


def allow_list():
    """The allowed licences and the packages accepted whatever their licence."""
    licences, packages = set(ALLOWED), set()
    path = ROOT / "scripts" / "licences-allow.txt"
    lines = path.read_text().splitlines() if path.exists() else []
    for line in (raw.split("#")[0].strip() for raw in lines):
        if line.startswith("package "):
            packages.add(line.split(None, 1)[1].strip())
        elif line:
            licences.add(line)
    return licences, packages


def allowed(expression, licences):
    """Whether an SPDX expression ("MIT OR Apache-2.0", "(A AND B)", "MIT/Apache-2.0") is met."""
    if not expression:
        return False
    tokens = re.findall(r"\(|\)|[^\s()]+", expression.replace("/", " OR "))
    value, rest = _either(tokens, licences)
    return value and not rest


def _either(tokens, licences):
    value, tokens = _both(tokens, licences)
    while tokens[:1] == ["OR"]:
        right, tokens = _both(tokens[1:], licences)
        value = value or right
    return value, tokens


def _both(tokens, licences):
    value, tokens = _one(tokens, licences)
    while tokens[:1] == ["AND"]:
        right, tokens = _one(tokens[1:], licences)
        value = value and right
    return value, tokens


def _one(tokens, licences):
    if not tokens:
        return False, []
    if tokens[0] == "(":
        value, rest = _either(tokens[1:], licences)
        return value, rest[1:] if rest[:1] == [")"] else rest
    name, rest = tokens[0].removesuffix("+"), tokens[1:]
    if rest[:1] == ["WITH"]:  # an exception only adds permissions
        rest = rest[2:]
    return name in licences, rest


def cargo_packages():
    """(name, version, licence) for every non-workspace package in the Cargo build."""
    out = subprocess.run(["cargo", "metadata", "--format-version", "1"], cwd=ROOT,
                         capture_output=True, text=True, check=True).stdout
    meta = json.loads(out)
    own = set(meta["workspace_members"])
    return [(p["name"], p["version"], p.get("license")) for p in meta["packages"] if p["id"] not in own]


def npm_packages(folder):
    """(name, version, licence) for every package package-lock.json installs outside dev."""
    path = ROOT / folder / "package-lock.json"
    if not path.exists():
        sys.exit(f"{path.relative_to(ROOT)} is missing: run npm install in {folder}/")
    lock = json.loads(path.read_text())
    found = []
    for path, entry in lock.get("packages", {}).items():
        if not path or entry.get("dev") or entry.get("link"):
            continue
        name = entry.get("name") or path.rsplit("node_modules/", 1)[-1]
        found.append((name, entry.get("version", "?"), entry.get("license")))
    return found


def python_packages(folder="."):
    """(name, version, licence) for DIR/pyproject's dependencies and theirs, as installed here."""
    import tomllib
    from importlib import metadata

    pyproject = (ROOT / folder / "pyproject.toml").read_text()
    wanted = tomllib.loads(pyproject)["project"].get("dependencies", [])
    queue, seen, found = list(wanted), set(), []
    while queue:
        requirement = queue.pop()
        name = _req_name(requirement)
        if name.lower() in seen:
            continue
        seen.add(name.lower())
        try:
            dist = metadata.distribution(name)
        except metadata.PackageNotFoundError:
            if ";" in requirement:  # only needed on other platforms or Python versions
                continue
            sys.exit(f"{name} is not installed: install the project first (.venv/bin/pip install -e .)")
        found.append((name, dist.version, _python_licence(dist.metadata)))
        queue += [r for r in dist.requires or [] if "extra ==" not in r]
    return found


def nuget_packages():
    """(name, version, licence) for every package the projects in src/ restore."""
    found = {}
    for lock in sorted(ROOT.glob("src/*/packages.lock.json")):
        for packages in json.loads(lock.read_text()).get("dependencies", {}).values():
            for name, entry in packages.items():
                if entry.get("type") != "Project":
                    found[name.lower()] = (name, entry.get("resolved", "?"))
    return [(name, version, _nuget_licence(name, version)) for name, version in found.values()]


def _nuget_licence(name, version):
    """The licence expression in the package's .nuspec, from the local NuGet cache."""
    cache = pathlib.Path(os.environ.get("NUGET_PACKAGES") or pathlib.Path.home() / ".nuget" / "packages")
    nuspec = cache / name.lower() / version.lower() / f"{name.lower()}.nuspec"
    if not nuspec.exists():
        sys.exit(f"{name} {version} is not in the NuGet cache: run dotnet restore first")
    found = re.search(r'<license\s+type="expression"[^>]*>([^<]+)</license>', nuspec.read_text())
    return found.group(1).strip() if found else None


GO_LIST = "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}"
# Phrases that identify a licence file's text, checked in order.
MAIN_LICENCE = re.compile(r"(?i)(licen[cs]e|copying)(\.(md|txt|rst))?")
LICENCE_TEXTS = [
    ("GNU LESSER GENERAL PUBLIC LICENSE", "LGPL"), ("GNU AFFERO GENERAL PUBLIC LICENSE", "AGPL"),
    ("GNU GENERAL PUBLIC LICENSE", "GPL"), ("Apache License", "Apache-2.0"),
    ("Mozilla Public License", "MPL-2.0"), ("free and unencumbered software", "Unlicense"),
    ("Permission is hereby granted, free of charge", "MIT"), ("Neither the name", "BSD-3-Clause"),
    ("Redistribution and use in source and binary forms", "BSD-2-Clause"),
    ("with or without fee is hereby granted, provided that", "ISC"),
    ("with or without fee is hereby granted", "0BSD"),
]


def go_packages():
    """(module, version, licence) for every module the packages in ./... import, tests excluded."""
    out = subprocess.run(["go", "list", "-mod=readonly", "-deps", "-f", GO_LIST, "./..."], cwd=ROOT,
                         capture_output=True, text=True, check=True).stdout
    modules = {tuple(line.split("\t")) for line in out.splitlines() if line.strip()}
    return [(path, version, _go_licence(path, folder)) for path, version, folder in sorted(modules)]


def _go_licence(path, folder):
    if not folder:
        sys.exit(f"{path} is not in the module cache: run go mod download first")
    files = [f for f in sorted(pathlib.Path(folder).glob("[LlCc][IiOo][CcPp][EeYy]*")) if f.is_file()]
    # The package's own licence file wins: notices for bundled code (LICENSE-3RD-PARTY) quote
    # other licences, which can name ones the package itself isn't under.
    own = [f for f in files if MAIN_LICENCE.fullmatch(f.name)]
    text = " ".join(" ".join(f.read_text(errors="replace").split()) for f in own or files)
    return next((spdx for phrase, spdx in LICENCE_TEXTS if phrase.lower() in text.lower()), None)


# POM licence names are free text: the usual spellings, mapped to SPDX ids, checked in order.
POM_LICENCES = [
    (r"lesser|lgpl", "LGPL"), (r"affero|agpl", "AGPL"), (r"gnu general|\bgpl", "GPL"),
    (r"apache", "Apache-2.0"), (r"\bmit\b", "MIT"), (r"eclipse distribution|\bedl\b", "BSD-3-Clause"),
    (r"eclipse public license.*2|epl.?2", "EPL-2.0"), (r"eclipse public|\bepl\b", "EPL-1.0"),
    (r"mozilla|mpl", "MPL-2.0"), (r"bsd.*(2|simplified|two)", "BSD-2-Clause"), (r"bsd", "BSD-3-Clause"),
    (r"\bcddl\b", "CDDL-1.0"), (r"public domain|cc0", "CC0-1.0"), (r"unicode", "Unicode-3.0"),
]


def gradle_packages():
    """(group:name, version, licence) for every package on a project's runtimeClasspath."""
    found = set()
    for lock in sorted(ROOT.glob("*/gradle.lockfile")):
        for line in lock.read_text().splitlines():
            coordinate, _, configurations = line.partition("=")
            if "runtimeClasspath" in configurations.split(",") and coordinate.count(":") == 2:
                found.add(tuple(coordinate.split(":")))
    return [(f"{g}:{n}", v, _pom_licence(g, n, v)) for g, n, v in sorted(found)]


def _pom_licence(group, name, version, depth=0):
    """The licence a POM in Gradle's cache names, following parent POMs."""
    cache = pathlib.Path(os.environ.get("GRADLE_USER_HOME") or pathlib.Path.home() / ".gradle")
    poms = sorted((cache / "caches/modules-2/files-2.1" / group / name / version).glob("*/*.pom"))
    if not poms:
        sys.exit(f"{group}:{name}:{version} is not in Gradle's cache: run the build first")
    pom = re.sub(r"(?s)<!--.*?-->", "", poms[0].read_text(errors="replace"))
    licence = re.search(r"(?s)<licenses>.*?<name>([^<]+)</name>", pom)
    if licence:
        text = licence.group(1).lower()
        return next((spdx for pattern, spdx in POM_LICENCES if re.search(pattern, text)), licence.group(1).strip())
    parent = re.search(r"(?s)<parent>.*?<groupId>([^<]+)</groupId>.*?<artifactId>([^<]+)</artifactId>"
                       r".*?<version>([^<]+)</version>", pom)
    return _pom_licence(*(x.strip() for x in parent.groups()), depth + 1) if parent and depth < 5 else None


def powershell_packages():
    """(name, version, licence) for every module the project's manifests require."""
    out = subprocess.run(["pwsh", "-NoProfile", "-NonInteractive", "-File", "scripts/powershell.ps1", "modules"],
                         cwd=ROOT, capture_output=True, text=True, check=False)
    if out.returncode:
        sys.exit(out.stderr.strip() or "scripts/powershell.ps1 modules failed")
    return [(m["name"], m["version"], _powershell_licence(m["folder"])) for m in json.loads(out.stdout or "[]")]


def _powershell_licence(folder):
    found = _go_licence(folder, folder)
    if found:
        return found
    manifests = sorted(pathlib.Path(folder).glob("*.psd1"))
    uri = re.search(r"LicenseUri\s*=\s*['\"]([^'\"]+)", manifests[0].read_text(errors="replace")) if manifests else None
    return next((spdx for pattern, spdx in POM_LICENCES if re.search(pattern, uri.group(1).lower())), None) if uri else None


def _req_name(requirement):
    return re.match(r"[A-Za-z0-9._-]+", requirement.strip()).group(0)


def _python_licence(meta):
    if meta.get("License-Expression"):
        return meta["License-Expression"]
    for classifier in meta.get_all("Classifier") or []:
        kind = classifier.rsplit(" :: ", 1)[-1]
        if classifier.startswith("License ::") and kind in CLASSIFIERS:
            return CLASSIFIERS[kind]
    text = (meta.get("License") or "").strip()
    return text if text and "\n" not in text and len(text) <= 60 else None


def main():
    kind = sys.argv[1] if len(sys.argv) > 1 else ""
    folder = sys.argv[2] if len(sys.argv) > 2 else "."
    readers = {"cargo": cargo_packages, "python": lambda: python_packages(folder),
               "npm": lambda: npm_packages(folder), "nuget": nuget_packages, "go": go_packages,
               "gradle": gradle_packages, "powershell": powershell_packages}
    if kind not in readers:
        sys.exit(__doc__)
    licences, accepted = allow_list()
    packages = readers[kind]()
    bad = [p for p in packages if p[0] not in accepted and not allowed(p[2], licences)]
    for name, version, licence in bad:
        print(f"{name} {version}: {licence or 'no licence stated'}")
    if bad:
        print("These licences are not allowed. Replace the package, or allow it in "
              "scripts/licences-allow.txt with a comment saying why.")
        return 1
    print(f"{len(packages)} dependencies, all licences allowed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
