"""Units of brace languages for quality.py: JavaScript, TypeScript, Svelte and Vue scripts, C,
C++, Java, C# and Go.

A unit is a brace block that follows a parameter list: `name(...) {`, `function (...) {`,
`(...) => {`, with an optional return type between. Blocks inside a unit (callbacks, arrow
functions, local functions) count toward it, as closures do in the Rust and Python readers.
"""

import re

EXTENSIONS = {
    ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".svelte", ".vue",
    ".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".java", ".cs", ".go",
}
NOT_NAMES = {"if", "for", "while", "switch", "catch", "with", "return", "sizeof", "foreach",
             "using", "lock", "fixed", "typeof", "await", "new", "else", "do"}
BRANCH = re.compile(r"\b(if|for|while|case|catch)\b|&&|\|\||\?\?|(?<!\?)\?(?![.:?=])")
# What may sit between a parameter list and its body: a return type, qualifiers, throws.
SUFFIX = re.compile(
    r"\s*(:\s*[\w$<>\[\]{}.,|&?\s'\"]*|->\s*[\w<>:,*&\s]*|(const|noexcept|override|final|async"
    r"|throws\s+[\w.,\s]+|[\w*.\[\]]+)(\s+(const|noexcept|override|final))*)?\s*(=>)?\s*$"
)
SCRIPT = re.compile(r"(<script[^>]*>)(.*?)(</script>)", re.S)


def script_only(src):
    """A Svelte or Vue file with everything outside its <script> blocks blanked."""
    out, last = [], 0
    for m in SCRIPT.finditer(src):
        out.append(blank_lines(src[last : m.start(2)]))
        out.append(m.group(2))
        last = m.end(2)
    out.append(blank_lines(src[last:]))
    return "".join(out)


def blank_lines(text):
    return "\n" * text.count("\n")


def blank_quoted(src, i, keep):
    quote, j = src[i], i + 1
    while j < len(src) and src[j] != quote:
        j += 2 if src[j] == "\\" else 1
    j = min(j + 1, len(src))
    return (src[i:j] if keep else quote * 2 + blank_lines(src[i:j])), j


def strip(src, keep_strings=False):
    """Blank out comments (and string contents, unless kept), keeping line numbers."""
    out, i = [], 0
    while i < len(src):
        if src.startswith("//", i):
            j = src.find("\n", i)
            text, i = "", len(src) if j < 0 else j
        elif src.startswith("/*", i):
            j = src.find("*/", i)
            j = len(src) if j < 0 else j + 2
            text, i = blank_lines(src[i:j]), j
        elif src[i] in "\"'`":
            text, i = blank_quoted(src, i, keep_strings)
        else:
            text, i = src[i], i + 1
        out.append(text)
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
    """The function's name, or None when the parentheses belong to a statement."""
    before = s[:open_].rstrip()
    before = re.sub(r"<[^<>()]*>$", "", before).rstrip()  # generic parameters
    before = re.sub(r"\basync$", "", before).rstrip()
    if before.endswith("=") and not before.endswith("=="):
        name = re.search(r"([A-Za-z_$][\w$]*)\s*(:[^=]*)?=$", before)
        return name.group(1) if name else "<arrow>"
    ident = re.search(r"([A-Za-z_$][\w$]*)$", before)
    if not ident:
        return "<arrow>"
    word = ident.group(1)
    return None if word in NOT_NAMES else ("<anonymous>" if word == "function" else word)


def count_params(text):
    depth, parts, cur = 0, [], ""
    for ch in text:
        depth += 1 if ch in "<([{" else -1 if ch in ">)]}" else 0
        if ch == "," and depth == 0:
            parts.append(cur)
            cur = ""
        else:
            cur += ch
    names = [p.strip() for p in parts + [cur] if p.strip()]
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
        "cc": 1 + len(BRANCH.findall(body)),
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
