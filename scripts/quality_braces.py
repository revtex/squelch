"""Units of brace languages for quality.py: JavaScript, TypeScript, Svelte and Vue scripts, C,
C++, Java, C# and Go.

A unit is a brace block that follows a parameter list: `name(...) {`, `function (...) {`,
`(...) => {`, with an optional return type between. Blocks inside a unit (callbacks, arrow
functions, local functions) count toward it, as closures do in the Rust and Python readers.
"""

import pathlib
import re
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import quality_strip

strip = quality_strip.strip  # architecture_imports.py reads imports through quality_braces.strip
blank_lines = quality_strip.blank_lines
EXTENSIONS = {
    ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".svelte", ".vue",
    ".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".java", ".cs", ".go",
}
NOT_NAMES = {"if", "for", "while", "switch", "catch", "with", "return", "sizeof", "foreach",
             "using", "lock", "fixed", "typeof", "await", "new", "else", "do"}
BRANCH = re.compile(r"\b(if|for|while|case|catch)\b|&&|\|\||\?\?|(?<!\?)\?(?![.:?=])")
# A ? that is part of a type, not an operator: C# `string? a`, `List<int?>`, `(int?)x`, and
# Java's wildcard `List<?>`, `<? extends T>`.
TYPE_MARK = re.compile(r"(?<=[\w>\]])\?(?=\s*[>,)\]\[]|\s+[A-Za-z_])|(?<=[<,])\s*\?(?=\s*([>,]|extends\b|super\b))")
# A parenthesised head that opens a type, not a function: `class Point(int x, int y)` (C#
# primary constructors, Java records), and a base class built by a call, `extends mixin(B)`.
TYPE_HEAD = re.compile(r"\b((class|record|struct|interface|enum)\s+[\w$]+\s*(<[^()]*>)?|extends\s+[\w$.]+"
                       r"|(class|record|struct)\b[^;{}]*\)\s*:\s*[\w.]+\s*(<[^()]*>)?)\s*$")
ARROWS = re.compile(r"[=-]>|[<>]=")
# What may sit between a parameter list and its body: a return type, qualifiers, throws.
SUFFIX = re.compile(
    r"\s*(:\s*[\w$<>\[\]{}.,|&?\s'\"]*|->\s*[\w<>:,*&\s]*|(const|noexcept|override|final|async"
    r"|throws\s+[\w.,\s]+|[\w*.\[\]]+)(\s+(const|noexcept|override|final))*)?\s*(=>)?\s*$"
)
SCRIPT = re.compile(r"(<script[^>]*>)(.*?)(</script>)", re.DOTALL)


def script_only(src):
    """A Svelte or Vue file with everything outside its <script> blocks blanked."""
    out, last = [], 0
    for m in SCRIPT.finditer(src):
        out.append(blank_lines(src[last : m.start(2)]))
        out.append(m.group(2))
        last = m.end(2)
    out.append(blank_lines(src[last:]))
    return "".join(out)


def matching(s, i, pair, step):
    """Index of the bracket matching the one at i, searching in direction step (+1 or -1)."""
    depth = 0
    while 0 <= i < len(s):
        depth += {pair[0]: step, pair[1]: -step}.get(s[i], 0)
        if depth == 0:
            return i
        i += step
    return -1


def params_before(s, brace):
    """(open paren, close paren) of the parameter list a body at `brace` belongs to, if any."""
    close = s.rfind(")", max(0, brace - 160), brace)
    if close < 0 or not SUFFIX.fullmatch(s[close + 1 : brace]):
        return None
    open_ = matching(s, close, ")(", -1)
    before = s[:open_].rstrip()
    if before.endswith(")"):  # Go: func name(params) (results) {
        return params_before(s, len(before))
    return (open_, close) if open_ >= 0 else None


def head_name(s, open_):
    """The function's name, or None when the parentheses belong to a statement or a type."""
    before = s[:open_].rstrip()
    before = re.sub(r"<[^<>()]*>$", "", before).rstrip()  # generic parameters
    before = re.sub(r"\basync$", "", before).rstrip()
    if type_head(s, open_):
        return None
    if before.endswith("=") and not before.endswith("=="):
        name = re.search(r"([A-Za-z_$][\w$]*)\s*(:[^=]*)?=$", before)
        return name.group(1) if name else "<arrow>"
    ident = re.search(r"([A-Za-z_$][\w$]*)$", before)
    if not ident:
        return "<arrow>"
    word = ident.group(1)
    return None if word in NOT_NAMES else ("<anonymous>" if word == "function" else word)


def type_head(s, open_):
    """Whether the parentheses at open_ belong to a class, record or struct head."""
    start = max(s.rfind(c, 0, open_) for c in ";{}") + 1
    return TYPE_HEAD.search(s, start, open_) is not None


def split_top_level(text):
    """text split at the commas outside brackets; the > of => and -> closes none."""
    depth, parts, cur = 0, [], ""
    for ch in ARROWS.sub("  ", text):
        depth += 1 if ch in "<([{" else -1 if ch in ">)]}" else 0
        if ch == "," and depth == 0:
            parts.append(cur)
            cur = ""
        else:
            cur += ch
    return parts + [cur]


def count_params(text):
    names = [p.strip() for p in split_top_level(text) if p.strip()]
    return len([p for p in names if p != "void" and not p.startswith("this")])


def candidates(s):
    for m in re.finditer(r"\{", s):
        found = params_before(s, m.start())
        name = head_name(s, found[0]) if found else None
        end = matching(s, m.start(), "{}", 1) if name else -1
        if end > 0:
            yield found, name, m.start(), end


def unit(s, rel, found, name, end):
    start = s.rfind("\n", 0, found[0]) + 1
    body = s[found[1] : end + 1]
    return {
        "where": f"{rel}:{s.count(chr(10), 0, found[0]) + 1}",
        "name": name,
        "loc": sum(1 for x in s[start : end + 1].split("\n") if x.strip()),
        "cc": 1 + len(BRANCH.findall(TYPE_MARK.sub(" ", body))),
        "params": count_params(s[found[0] + 1 : found[1]]),
        "last": s.count("\n", 0, end) + 1,
    }


def go_func(s, open_):
    """Go conditions have no parentheses, so a Go unit must start with `func`."""
    statement = re.split(r"[;{}\n]", s[:open_])[-1]
    return re.search(r"\bfunc\b", statement) is not None


def units(path, rel):
    src = path.read_text(errors="replace")
    src = script_only(src) if path.suffix in (".svelte", ".vue") else src
    s = strip(src)
    found, covered_to = [], -1
    for params, name, brace, end in candidates(s):
        if path.suffix == ".go" and not go_func(s, params[0]):
            continue
        if brace > covered_to:  # not inside a unit already found
            found.append(unit(s, rel, params, name, end))
            covered_to = end
    return found, strip(src, keep_strings=True).split("\n")
