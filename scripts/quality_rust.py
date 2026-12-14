"""Units of Rust files for quality.py.

A unit is a `fn` with a body; closures count toward the function that holds them, and the
`#[cfg(test)]` module is left out. Complexity is 1, plus each if, while, for, loop, &&, ||
(not the || that opens a closure), ?, and match arm beyond the first.
"""

import pathlib
import re
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import quality_braces

RAW = re.compile(r'(?<!\w)b?r(#*)"')


def blank_comment(src, i):
    if src.startswith("//", i):
        j = src.find("\n", i)
        return "", len(src) if j < 0 else j
    j = src.find("*/", i)
    j = len(src) if j < 0 else j + 2
    return "\n" * src.count("\n", i, j), j


def blank_string(src, i, raw):
    if raw:
        end = '"' + raw.group(1)
        j = src.find(end, i + len(raw.group(0)))
        j = len(src) if j < 0 else j + len(end)
    else:
        j = i + 1
        while j < len(src) and src[j] != '"':
            j += 2 if src[j] == "\\" else 1
        j += 1
    return '""' + "\n" * src.count("\n", i, j), j


def raw_string_at(src, i):
    """The r"...", r#"..."# or br"..." opening at i, if one does."""
    return RAW.match(src, i) if src[i] in "br" else None


def strip_rust(src):
    """Blank out comments and string contents, keeping line numbers."""
    out, i = [], 0
    while i < len(src):
        raw = raw_string_at(src, i)
        char = re.match(r"'(\\.|[^\\'])'", src[i : i + 5]) if src[i] == "'" else None
        if src.startswith(("//", "/*"), i):
            text, i = blank_comment(src, i)
        elif raw or src[i] == '"':
            text, i = blank_string(src, i, raw)
        elif char:
            text, i = "' '", i + len(char.group(0))
        else:
            text, i = src[i], i + 1
        out.append(text)
    return "".join(out)


def closing(s, i, pair):
    depth = 1
    while i < len(s) and depth:
        depth += {pair[0]: 1, pair[1]: -1}.get(s[i], 0)
        i += 1
    return i


def rust_params(text):
    self_arg = re.compile(r"\s*&?\s*('\w+\s+)?(mut\s+)?self(\s*:.*)?\s*", re.DOTALL)
    return sum(1 for p in quality_braces.split_top_level(text) if p.strip() and not self_arg.fullmatch(p))


RUST_BRANCH = re.compile(r"\b(if|while|for|loop)\b|&&|\|\||\?|=>")
# A || where an operand should be opens a closure with no parameters: `map(|| 1)`, `move || x`.
CLOSURE = re.compile(r"([(\[{,;=:&>]|\bmove|\breturn)(\s*)\|\|")


def complexity(body):
    body = CLOSURE.sub(r"\1\2  ", body)
    return 1 + len(RUST_BRANCH.findall(body)) - len(re.findall(r"\bmatch\b", body))


def rust_unit(rel, s, fm):
    close = closing(s, fm.end(), "()")
    brace, semi = s.find("{", close), s.find(";", close)
    if brace < 0 or 0 <= semi < brace:
        return None
    end = closing(s, brace + 1, "{}")
    body = s[brace:end]
    return {
        "where": f"{rel}:{s.count(chr(10), 0, fm.start()) + 1}",
        "name": fm.group(1),
        "loc": sum(1 for x in s[fm.start() : end].split("\n") if x.strip()),
        "cc": complexity(body),
        "params": rust_params(s[fm.end() : close - 1]),
        "last": s.count("\n", 0, end) + 1,
    }


def rust_units(path, rel):
    s = strip_rust(path.read_text())
    for tests in reversed(list(re.finditer(r"#\[cfg\(test\)\]\s*mod\s+\w+\s*\{", s))):
        end = closing(s, tests.end(), "{}")  # blank the test module, keeping line numbers
        s = s[: tests.start()] + re.sub(r"[^\n]", " ", s[tests.start() : end]) + s[end:]
    found = (rust_unit(rel, s, m) for m in re.finditer(r"\bfn\s+(\w+)\s*(<[^{;]*?>)?\s*\(", s))
    return [u for u in found if u], s.split("\n")
