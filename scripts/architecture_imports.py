"""Reads which project files each source file uses, per language, for scripts/architecture.py.

`uses(path)` returns (line, target) pairs: target is a project file or folder that `path`
imports. Imports of anything outside the project (libraries, the standard library) are left
out. Languages without a reader here are listed by `READ` so the report can say so.
"""

import ast
import functools
import pathlib
import re

import quality
import quality_braces

ROOT = quality.ROOT
JS_EXTS = [".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts", ".svelte", ".vue"]
JS_IMPORT = re.compile(
    r"""(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire\s*\(\s*|\bexport\s[^;'"]*?from\s*)(['"])(\.{1,2}/[^'"]*)\1"""
)
GJS_IMPORT = re.compile(r"\bMe\.imports((?:\.\w+)+)")


def first_existing(candidates):
    return next((c for c in candidates if c.exists()), None)


def numbered(text, pattern):
    """(line, match) for every match of pattern in text."""
    return [(text.count("\n", 0, m.start()) + 1, m) for m in pattern.finditer(text)]


# ---- Rust ---------------------------------------------------------------------------------

@functools.cache
def rust_crates():
    """Workspace crate names (as written in code: underscores) -> crate folder."""
    crates = {}
    for manifest in ROOT.rglob("Cargo.toml"):
        folders = manifest.relative_to(ROOT).parts[:-1]
        if quality.SKIP_DIRS & set(folders) or any(f.startswith(".") for f in folders):
            continue
        found = re.search(r'(?ms)^\[package\].*?^name\s*=\s*"([^"]+)"', manifest.read_text())
        if found:
            crates[found.group(1).replace("-", "_")] = manifest.parent
    return crates


def crate_of(path):
    return next((d for d in path.parents if (d / "Cargo.toml").exists()), ROOT)


def rust_module(crate_dir, segments):
    """The file or folder for the longest prefix of a module path inside a crate."""
    src = crate_dir / "src"
    for k in range(len(segments), 0, -1):
        base = src.joinpath(*segments[:k])
        hit = first_existing([base.with_suffix(".rs"), base / "mod.rs"])
        if hit:
            return hit
    return first_existing([src / "lib.rs", src / "main.rs"]) or crate_dir


def rust_paths(text):
    """(line, crate word, segments) for every `word::a::b` and `word::{a, b}` path."""
    found = []
    for line, m in numbered(text, re.compile(r"\b(\w+)::(\{[^}]*\}|\w+(?:::\w+)*)")):
        word, rest = m.group(1), m.group(2)
        for part in rest.strip("{}").split(","):
            segments = [s for s in re.findall(r"\w+", part.split(" as ")[0]) if s != "self"]
            found.append((line, word, segments))
    return found


def module_dir(path):
    """The folder holding a Rust file's child modules."""
    return path.parent if path.name in ("mod.rs", "lib.rs", "main.rs") else path.with_suffix("")


def rust_target(path, word, segments, crates):
    """The file or folder a path starting with `word::` refers to, if it is in the project."""
    own = crate_of(path)
    if word == "crate":
        return rust_module(own, segments)
    if word in crates and crates[word] != own:
        return rust_module(crates[word], segments)
    child = module_dir(path) / word  # a child module, named without crate::
    return first_existing([child.with_suffix(".rs"), child / "mod.rs"])


def rust_uses(path):
    text = quality.strip_rust(path.read_text())
    crates = rust_crates()
    found = [(line, rust_target(path, w, s, crates)) for line, w, s in rust_paths(text)]
    return [(line, t) for line, t in found if t]


# ---- Python -------------------------------------------------------------------------------

def python_module(dotted, bases):
    """The project file for the longest prefix of a dotted module name, if any."""
    parts = dotted.split(".")
    for k in range(len(parts), 0, -1):
        for base in bases:
            stem = base.joinpath(*parts[:k])
            hit = first_existing([stem.with_suffix(".py"), stem / "__init__.py"])
            if hit:
                return hit
    return None


@functools.cache
def python_roots():
    """Where absolute imports start: the project root and each Python project's folder, with src/."""
    folders = [ROOT] + [m.parent for name in ("pyproject.toml", "setup.py") for m in ROOT.rglob(name)
                        if not any(f.startswith(".") for f in m.relative_to(ROOT).parts[:-1])]
    return [r for f in dict.fromkeys(folders) for r in (f, f / "src") if r.is_dir()]


def python_names(node, path):
    """(dotted names, search folders) that one import statement may refer to."""
    # A script run directly finds modules beside it first (Python puts its folder on sys.path).
    absolute = [path.parent, *python_roots()]
    if isinstance(node, ast.Import):
        return [a.name for a in node.names], absolute
    base = path.parent
    for _ in range(max(node.level - 1, 0)):
        base = base.parent
    bases = [base] if node.level else absolute
    module = node.module or ""
    return [f"{module}.{a.name}".strip(".") for a in node.names], bases


def python_uses(path):
    out = []
    for node in ast.walk(ast.parse(path.read_text())):
        if isinstance(node, (ast.Import, ast.ImportFrom)):
            names, bases = python_names(node, path)
            out += [(node.lineno, t) for t in (python_module(n, bases) for n in names) if t]
    return out


# ---- JavaScript, TypeScript, Svelte, Vue, GJS ---------------------------------------------

def js_target(folder, spec):
    base = (folder / spec).resolve()
    candidates = [base] + [base.with_name(base.name + e) for e in JS_EXTS]
    candidates += [base / f"index{e}" for e in JS_EXTS]
    hit = first_existing(candidates)
    return hit if hit and ROOT in hit.parents else None


def gjs_root(path):
    return next((d for d in path.parents if (d / "metadata.json").exists()), None)


def js_uses(path):
    text = quality_braces.strip(path.read_text(), keep_strings=True)
    out = [(line, js_target(path.parent, m.group(2))) for line, m in numbered(text, JS_IMPORT)]
    root = gjs_root(path)
    if root:  # Cinnamon/GJS: Me.imports.lib.logic is lib/logic.js
        for line, m in numbered(text, GJS_IMPORT):
            out.append((line, js_target(root, "./" + m.group(1).strip(".").replace(".", "/"))))
    return [(line, t) for line, t in out if t]


# ---- Go, C and C++ ------------------------------------------------------------------------

@functools.cache
def go_module():
    mod = ROOT / "go.mod"
    found = re.search(r"(?m)^module\s+(\S+)", mod.read_text()) if mod.exists() else None
    return found.group(1) if found else None


def go_uses(path):
    module = go_module()
    if not module:
        return []
    pattern = re.compile(r'"' + re.escape(module) + r'/([^"]+)"')
    return [(line, ROOT / m.group(1)) for line, m in numbered(path.read_text(), pattern)
            if (ROOT / m.group(1)).exists()]


def c_uses(path):
    pattern = re.compile(r'(?m)^\s*#\s*include\s*"([^"]+)"')
    out = []
    for line, m in numbered(path.read_text(), pattern):
        hit = first_existing([path.parent / m.group(1), ROOT / m.group(1), ROOT / "include" / m.group(1)])
        if hit:
            out.append((line, hit.resolve()))
    return out


# ---- C# -----------------------------------------------------------------------------------

CS_USING = re.compile(r"(?m)^\s*(?:global\s+)?using\s+(?:static\s+)?(?:\w+\s*=\s*)?([\w.]+)\s*;")


@functools.cache
def cs_projects():
    """{root namespace: project folder} for every .csproj in the project (bin and obj skipped)."""
    found = {}
    for csproj in ROOT.rglob("*.csproj"):
        if {"bin", "obj"} & set(csproj.relative_to(ROOT).parts):
            continue
        named = re.search(r"<RootNamespace>\s*([\w.]+)\s*</RootNamespace>", csproj.read_text())
        found[named.group(1) if named else csproj.stem] = csproj.parent
    return found


def cs_uses(path):
    """The project folders whose namespaces `path` imports with `using`."""
    out = []
    for line, m in numbered(path.read_text(), CS_USING):
        name = m.group(1)
        owners = [ns for ns in cs_projects() if name == ns or name.startswith(ns + ".")]
        if owners:
            out.append((line, cs_projects()[max(owners, key=len)]))
    return out


# ---- Java ---------------------------------------------------------------------------------

JAVA_IMPORT = re.compile(r"(?m)^\s*import\s+(?:static\s+)?([\w.]+?)(?:\.\*)?\s*;")


@functools.cache
def java_roots():
    """Every src/main/java folder in the project (build output skipped)."""
    return [p for p in ROOT.rglob("src/main/java") if "build" not in p.relative_to(ROOT).parts]


def java_target(dotted):
    """The project file or package folder an import names, trying shorter names for static
    imports and nested classes (a.b.C.member is a/b/C.java)."""
    parts = dotted.split(".")
    for end in range(len(parts), 0, -1):
        rel = pathlib.Path(*parts[:end])
        for root in java_roots():
            hit = first_existing([(root / rel).with_suffix(".java"), root / rel])
            if hit:
                return hit
    return None


def java_uses(path):
    out = []
    for line, m in numbered(path.read_text(), JAVA_IMPORT):
        hit = java_target(m.group(1))
        if hit:
            out.append((line, hit))
    return out


# ---- PowerShell ---------------------------------------------------------------------------

# Dot-sourcing, `using module` and Import-Module of a path under $PSScriptRoot, or a relative path.
PS_USE = re.compile(
    r"(?mi)^\s*(?:\.|using\s+module|Import-Module)\s+\(?(?:Join-Path\s+)?['\"]?(\$PSScriptRoot)?[/\\]?([\w./\\-]+)['\"]?"
)


def ps_uses(path):
    out = []
    for line, m in numbered(path.read_text(errors="replace"), PS_USE):
        target = (path.parent / m.group(2).replace("\\", "/")).resolve()
        if (m.group(1) or m.group(2).startswith(".")) and target.is_file():
            out.append((line, target))
    return out


READ = {".rs": rust_uses, ".py": python_uses, ".go": go_uses, ".cs": cs_uses, ".java": java_uses}
READ.update(dict.fromkeys(JS_EXTS, js_uses))
READ.update(dict.fromkeys([".ps1", ".psm1"], ps_uses))
READ.update(dict.fromkeys([".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh"], c_uses))


def uses(path):
    reader = READ.get(path.suffix.lower())
    return [(line, pathlib.Path(t)) for line, t in reader(path)] if reader else []
