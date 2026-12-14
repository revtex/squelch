"""Units of Python files for quality.py, read with Python's own parser (ast).

A unit is a function or method; a function nested in it is a unit of its own, a lambda is not.
Complexity is 1, plus each if, loop, except, assert, comprehension and its ifs, boolean
operator, and match case beyond the first.
"""

import ast

PY_BRANCH = (ast.If, ast.IfExp, ast.For, ast.AsyncFor, ast.While, ast.ExceptHandler,
             ast.Assert, ast.comprehension)
FUNCS = (ast.FunctionDef, ast.AsyncFunctionDef)


def py_complexity(node):
    cc = 1
    for n in walk_own(node):
        cc += isinstance(n, PY_BRANCH)
        cc += len(n.values) - 1 if isinstance(n, ast.BoolOp) else 0
        cc += len(n.ifs) if isinstance(n, ast.comprehension) else 0
        cc += len(n.cases) - 1 if isinstance(n, ast.Match) else 0
    return cc


def walk_own(node):
    """The nodes of a function, without the functions and classes nested in it."""
    todo = list(ast.iter_child_nodes(node))
    while todo:
        n = todo.pop()
        if not isinstance(n, (*FUNCS, ast.ClassDef)):
            yield n
            todo.extend(ast.iter_child_nodes(n))


def py_lines(node, code_lines):
    own = set(range(node.lineno, node.end_lineno + 1))
    for n in ast.walk(node):
        if n is not node and isinstance(n, (*FUNCS, ast.ClassDef)):
            own -= set(range(n.lineno, n.end_lineno + 1))
    return len(own & code_lines)


def py_params(node):
    a = node.args
    names = [x.arg for x in a.posonlyargs + a.args + a.kwonlyargs]
    names += [x.arg for x in (a.vararg, a.kwarg) if x]
    return len(names) - (1 if names[:1] in (["self"], ["cls"]) else 0)


def py_code_lines(src, tree):
    docs = set()
    for n in ast.walk(tree):
        body = getattr(n, "body", None)
        first = body[0] if isinstance(body, list) and body else None
        if isinstance(first, ast.Expr) and isinstance(getattr(first, "value", None), ast.Constant):
            docs |= set(range(first.lineno, first.end_lineno + 1))
    lines = src.split("\n")
    return {i for i, t in enumerate(lines, 1) if t.strip() and not t.strip().startswith("#")} - docs


def python_units(path, rel):
    src = path.read_text()
    tree = ast.parse(src)
    code = py_code_lines(src, tree)
    units = [
        {"where": f"{rel}:{n.lineno}", "name": n.name, "loc": py_lines(n, code),
         "cc": py_complexity(n), "params": py_params(n), "last": n.end_lineno}
        for n in ast.walk(tree) if isinstance(n, FUNCS)
    ]
    lines = src.split("\n")
    return units, [lines[i - 1] if i in code else "" for i in range(1, len(lines) + 1)]
