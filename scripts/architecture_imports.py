"""Reads which project files each source file uses, per language, for scripts/architecture.py.

`uses(path)` returns (line, target) pairs: target is a project file or folder that `path`
imports. Imports of anything outside the project (libraries, the standard library) are left
out. Languages without a reader here are listed by `READ` so the report can say so.
"""

import ast
import functools
import json
import pathlib
import re

import quality
import quality_braces

ROOT = quality.ROOT
JS_EXTS = [".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts", ".svelte", ".vue"]
JS_IMPORT = re.compile(
    r"""(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire\s*\(\s*|\bexport\s[^;'"]*?from\s*)(['"])([^'"]+)\1"""
)
GJS_IMPORT = re.compile(r"\bMe\.imports((?:\.\w+)+)")


def first_existing(candidates):
    return next((c for c in candidates if c.exists()), None)


def nearest(folder, has):
    """The first folder from folder up to the project root for which has(folder) is true."""
    for d in (folder, *folder.parents):
        if has(d):
            return d
        if d == ROOT:
            return None
    return None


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
        if quality.skipped_folder(folders):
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


RUST_USE = re.compile(r"\buse\s+([\w:{}\s,*]+);")
RUST_PATH = re.compile(r"\b\w+(?:::\w+)+")


def split_top(text):
    """text split at the commas outside braces, empty parts left out."""
    parts, depth = [""], 0
    for char in text:
        depth += (char == "{") - (char == "}")
        if char == "," and depth == 0:
            parts.append("")
        else:
            parts[-1] += char
    return [p.strip() for p in parts if p.strip()]


def expand_use(tree, prefix=()):
    """Each path a use tree names, as segments: `crate::{a, b::{self, c as d}}` gives crate::a,
    crate::b and crate::b::c (renames and globs dropped; `self` past the start is its prefix)."""
    head, brace, inner = re.sub(r"\s+as\s+\w+", "", tree).partition("{")
    path = list(prefix) + [s.strip() for s in head.split("::") if s.strip() not in ("", "*")]
    if not brace:
        return [[s for i, s in enumerate(path) if s != "self" or i == 0]]
    return [found for part in split_top(inner[: inner.rfind("}")]) for found in expand_use(part, path)]


def rust_paths(text):
    """(line, offset, segments) for every path in a use statement or elsewhere in the code."""
    found = [(line, m.start(), segments) for line, m in numbered(text, RUST_USE) for segments in expand_use(m.group(1))]
    rest = RUST_USE.sub(lambda m: re.sub(r"[^\n]", " ", m.group(0)), text)
    return found + [(line, m.start(), m.group(0).split("::")) for line, m in numbered(rest, RUST_PATH)]


def block_end(text, i):
    """The index just past the brace that closes the block opened just before i."""
    depth = 1
    while i < len(text) and depth:
        depth += (text[i] == "{") - (text[i] == "}")
        i += 1
    return i


def inline_modules(text):
    """(start, end, name) of every `mod name { ... }` written inline in a file."""
    return [(m.start(), block_end(text, m.end()), m.group(1)) for m in re.finditer(r"\bmod\s+(\w+)\s*\{", text)]


def module_of(path):
    """A Rust file's module path in its crate (src/a/b.rs is a::b), or None outside src/."""
    try:
        parts = list(path.relative_to(crate_of(path) / "src").with_suffix("").parts)
    except ValueError:
        return None
    return parts[:-1] if parts[-1] in ("mod", "lib", "main") else parts


def module_dir(path):
    """The folder holding a Rust file's child modules."""
    return path.parent if path.name in ("mod.rs", "lib.rs", "main.rs") else path.with_suffix("")


def rust_relative(path, segments, inline):
    """The file a `self::` or `super::` path refers to, from the module the path is written in."""
    module = module_of(path)
    if module is None:
        return None
    module = module + inline
    while segments and segments[0] in ("self", "super"):
        if segments[0] == "super" and not module:
            return None
        module = module[:-1] if segments[0] == "super" else module
        segments = segments[1:]
    return rust_module(crate_of(path), module + segments)


def rust_target(path, segments, inline, crates):
    """The file or folder a path refers to, if it is in the project."""
    own, word, rest = crate_of(path), segments[0], segments[1:]
    if word == "crate":
        return rust_module(own, rest)
    if word in ("self", "super"):
        return rust_relative(path, segments, inline)
    if word in crates and crates[word] != own:
        return rust_module(crates[word], rest)
    child = module_dir(path) / word  # a child module, named without crate::
    return first_existing([child.with_suffix(".rs"), child / "mod.rs"])


def rust_uses(path):
    text = quality.strip_rust(path.read_text())
    crates, modules = rust_crates(), inline_modules(text)
    found = [(line, rust_target(path, segments, [n for a, b, n in modules if a <= at < b], crates))
             for line, at, segments in rust_paths(text) if segments]
    return sorted(((line, t) for line, t in found if t), key=lambda use: use[0])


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


def js_config_aliases(config):
    """[(pattern, target folders)] from one tsconfig/jsconfig's compilerOptions.paths."""
    try:
        text = re.sub(r",(\s*[}\]])", r"\1", quality_braces.strip(config.read_text(), keep_strings=True))
        options = json.loads(text).get("compilerOptions") or {}
    except (ValueError, OSError, AttributeError):
        return []
    base = config.parent / str(options.get("baseUrl", "."))
    paths = options.get("paths") if isinstance(options.get("paths"), dict) else {}
    return [(pattern, [base / t for t in targets if isinstance(t, str)])
            for pattern, targets in paths.items() if pattern.count("*") <= 1 and isinstance(targets, list)]


@functools.cache
def js_aliases(folder):
    """The path aliases of the tsconfig*.json and jsconfig.json files in the nearest folder that has any."""
    home = nearest(folder, lambda d: any(d.glob("tsconfig*.json")) or (d / "jsconfig.json").exists())
    configs = sorted(home.glob("tsconfig*.json")) + sorted(home.glob("jsconfig.json")) if home else []
    return [alias for config in configs for alias in js_config_aliases(config)]


def alias_match(pattern, spec):
    """What the * in an alias pattern stands for in spec ("" for a pattern without one), or None."""
    head, star, tail = pattern.partition("*")
    if not star:
        return "" if spec == pattern else None
    fits = spec.startswith(head) and spec.endswith(tail) and len(spec) >= len(head) + len(tail)
    return spec[len(head):len(spec) - len(tail)] if fits else None


def js_alias_target(folder, spec):
    """The project file an aliased import (such as @/lib/x with "@/*": ["./src/*"]) names."""
    for pattern, targets in js_aliases(folder):
        middle = alias_match(pattern, spec)
        fulls = [] if middle is None else [pathlib.Path(str(t).replace("*", middle)) for t in targets]
        hit = next(filter(None, (js_target(f.parent, "./" + f.name) for f in fulls)), None)
        if hit:
            return hit
    return None


def js_spec_target(folder, spec):
    return js_target(folder, spec) if spec.startswith(("./", "../")) else js_alias_target(folder, spec)


def js_uses(path):
    text = quality_braces.strip(path.read_text(), keep_strings=True)
    out = [(line, js_spec_target(path.parent, m.group(2))) for line, m in numbered(text, JS_IMPORT)]
    root = gjs_root(path)
    if root:  # Cinnamon/GJS: Me.imports.lib.logic is lib/logic.js
        for line, m in numbered(text, GJS_IMPORT):
            out.append((line, js_target(root, "./" + m.group(1).strip(".").replace(".", "/"))))
    return [(line, t) for line, t in out if t]


# ---- Go, C and C++ ------------------------------------------------------------------------

@functools.cache
def go_module(folder):
    """(module path, module folder) for the nearest go.mod at or above folder, or None."""
    home = nearest(folder, lambda d: (d / "go.mod").is_file())
    found = re.search(r"(?m)^module\s+(\S+)", (home / "go.mod").read_text()) if home else None
    return (found.group(1), home) if found else None


GO_IMPORT = re.compile(r'\bimport\s*(?:\([^)]*\)|[\w.]*\s*"[^"]*")')


def go_uses(path):
    """Project packages a Go file imports (import declarations only; comments are skipped)."""
    module, home = go_module(path.parent) or ("", None)
    text = quality_braces.strip(path.read_text(), keep_strings=True) if home else ""
    pattern = re.compile(r'"' + re.escape(module) + r'/([^"]+)"')
    out = []
    for block in GO_IMPORT.finditer(text):
        for m in pattern.finditer(text, block.start(), block.end()):
            if (home / m.group(1)).exists():
                out.append((text.count("\n", 0, m.start()) + 1, home / m.group(1)))
    return out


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
    try:
        return [(line, pathlib.Path(t)) for line, t in reader(path)] if reader else []
    except (UnicodeDecodeError, SyntaxError, ValueError):
        return []  # a file that can't be read or parsed: quality.py lists it and fails the checks
