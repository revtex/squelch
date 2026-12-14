"""Comments and literals of the brace languages, blanked for quality_braces.py and
architecture_imports.py, so a quote, slash or brace inside a literal can't hide the code after it.

Literals it knows:
  - "..." and '...' with backslash escapes (character literals too); left open, they end at
    the end of their line
  - JavaScript and TypeScript template literals `...${code}...`, and Go raw strings `...` in a
    file that declares `package name`
  - C# verbatim @"..." ("" is a quote), interpolated $"...{code}..." and $@"...", raw
    \"\"\"...\"\"\" strings, and Java text blocks
  - regular expression literals /.../flags where an expression can start
  - C++ digit separators (1'000) are not quotes
"""

import re

# What ends or interrupts each kind of quoted literal: an escape, a doubled quote, {{, a hole's
# opening, the closing quote, or (for one-line kinds) the end of the line.
STOPS = {
    '"': r'\\.|"|\n',
    "'": r"\\.|'|\n",
    "`": r"\\.|\$\{|`",
    "go`": r"`",
    '@"': r'""|"',
    '$@"': r'""|\{\{|\{|"',
    '@$"': r'""|\{\{|\{|"',
    '$"': r'\\.|\{\{|\{|"|\n',
}
STOPS = {k: re.compile(v, re.DOTALL) for k, v in STOPS.items()}
QUOTES = {'"', "'", "`"}
SPECIAL = re.compile(r"""/|["'`]|[$@]{1,3}\"""")
HOLE_STOPS = re.compile(r"""[{}/"'`]|[$@]{1,3}\"""")
OPENER = re.compile(r"""\$*("{3,})|\$@"|@\$"|@"|\$"|["'`]""")
GO_PACKAGE = re.compile(r"(?m)^package\s+\w+\s*(//.*)?$")
# What may come right before a regular expression literal (anything else makes / a division).
REGEX_AFTER = set("(,=:[!&|?{};+-*%~^")
REGEX_WORDS = re.compile(r"\b(return|typeof|case|do|else|in|of|new|delete|void|throw|yield|await"
                         r"|instanceof)$")
REGEX_BODY = re.compile(r"/(?![*/])(?:\\.|\[(?:\\.|[^\]\\\n])*\]|[^/\\\[\n])+/[A-Za-z]*")
DIGIT_SEPARATOR = re.compile(r"\b\d[\w']*$")


def blank_lines(text):
    return "\n" * text.count("\n")


def strip(src, keep_strings=False):
    """Blank out comments (and literal contents, unless kept), keeping line numbers."""
    scan, out, i = Scanner(src), [], 0
    kept = ("code", "literal") if keep_strings else ("code",)
    while i < len(src):
        m = SPECIAL.search(src, i)
        start = m.start() if m else len(src)
        out.append(src[i:start])
        if not m:
            break
        kind, i = scan.token(start)
        text = src[start:i]
        out.append(text if kind in kept else blanked(text, kind))
    return "".join(out)


def blanked(text, kind):
    """A comment as blank lines; a literal as "" and the line breaks it held."""
    return blank_lines(text) if kind == "comment" else '""' + blank_lines(text)


def regex_end(src, i):
    """End of the regular expression literal at i, or None when the / there divides."""
    m = REGEX_BODY.match(src, i) if expression_can_start(src, i) else None
    return m.end() if m else None


def expression_can_start(src, i):
    """Whether i follows an operator, an opening bracket or a keyword like return (where a / opens
    a regular expression) rather than an operand (where it divides)."""
    k = i - 1
    while k >= 0 and src[k] in " \t\r\n":
        k -= 1
    two = src[max(0, k - 1) : k + 1]
    if two in ("++", "--"):
        return False
    if k < 0 or src[k] in REGEX_AFTER or two == "=>":
        return True
    return REGEX_WORDS.search(src, max(0, k - 11), k + 1) is not None


def opener_at(src, i):
    """The opening of the literal at i, if one starts there (a ' in a number separates digits)."""
    if src[i] == "'" and DIGIT_SEPARATOR.search(src, max(0, i - 40), i):
        return None
    return OPENER.match(src, i)


def comment_end(src, i):
    if src.startswith("//", i):
        j = src.find("\n", i)
        return len(src) if j < 0 else j
    j = src.find("*/", i + 2)
    return len(src) if j < 0 else j + 2


class Scanner:
    """Finds where each comment and literal of one source text ends."""

    def __init__(self, src):
        self.src = src
        self.go = GO_PACKAGE.search(src) is not None

    def token(self, i):
        """(kind, end) of what starts at i: "comment", "literal" or a single "code" character."""
        src = self.src
        if src.startswith(("//", "/*"), i):
            return "comment", comment_end(src, i)
        if src[i] == "/":
            end = regex_end(src, i)
            return ("literal", end) if end else ("code", i + 1)
        m = opener_at(src, i)
        return ("literal", self.literal_end(m)) if m else ("code", i + 1)

    def literal_end(self, m):
        if m.group(1):  # raw string: ends at the same number of quotes
            j = self.src.find(m.group(1), m.end())
            return len(self.src) if j < 0 else j + len(m.group(1))
        key = "go`" if m.group() == "`" and self.go else m.group()
        return self.quoted_end(m.end(), STOPS[key])

    def quoted_end(self, j, stops):
        """End of a quoted literal whose contents start at j."""
        while True:
            m = stops.search(self.src, j)
            if not m:
                return len(self.src)
            if m.group() in ("{", "${"):
                j = self.hole_end(m.end())
            elif m.group() in QUOTES:
                return m.end()
            elif m.group() == "\n":  # a one-line literal left open
                return m.start()
            else:
                j = m.end()

    def hole_end(self, j):
        """Index just past the } that closes an interpolation hole whose code starts at j."""
        depth, src = 1, self.src
        while j < len(src) and depth:
            m = HOLE_STOPS.search(src, j)
            if not m:
                return len(src)
            if m.group() in "{}":
                depth += 1 if m.group() == "{" else -1
                j = m.end()
            else:
                j = self.token(m.start())[1]
        return j
