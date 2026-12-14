"""Units of PowerShell files for quality.py, read with PowerShell's own parser (pwsh).

A unit is a function or a class method; script blocks and functions inside it count toward it,
as closures do in the other readers. Complexity is 1, plus each if/elseif, loop, switch clause,
catch, trap, ternary, -and, -or and ??.
"""

import json
import pathlib
import shutil
import subprocess

EXTENSIONS = {".ps1", ".psm1"}

MEASURE = r"""
$ErrorActionPreference = 'Stop'
$L = 'System.Management.Automation.Language'
$isUnit = { param($n) $n -is "$L.FunctionDefinitionAst" -or $n -is "$L.FunctionMemberAst" }
$branchy = 'If|For|ForEach|While|DoWhile|DoUntil|Trap|Switch'
function Get-Branch($n) {
    $kind = $n.GetType().Name -replace '(Statement|Clause|Expression)?Ast$'
    if ($kind -eq 'If') { return $n.Clauses.Count }
    if ($kind -eq 'Switch') { return $n.Clauses.Count }
    if ($kind -match "^($branchy|Catch|Ternary)$") { return 1 }
    if ($kind -eq 'Binary' -and "$($n.Operator)" -in 'And', 'Or', 'QuestionQuestion') { return 1 }
    0
}
function Test-Outer($n) {
    for ($p = $n.Parent; $p; $p = $p.Parent) { if (& $isUnit $p) { return $false } }
    $true
}
function Get-Unit($u, $code) {
    $first = $u.Extent.StartLineNumber; $last = $u.Extent.EndLineNumber
    $cc = 1 + [int]($u.FindAll({ $true }, $true) | ForEach-Object { Get-Branch $_ } | Measure-Object -Sum).Sum
    $params = if ($u.Parameters) { $u.Parameters.Count } elseif ($u.Body.ParamBlock) {
        $u.Body.ParamBlock.Parameters.Count } else { 0 }
    @{ name = $u.Name; line = $first; last = $last; cc = $cc; params = $params
       loc = @($code | Where-Object { $_ -ge $first -and $_ -le $last }).Count }
}
$out = foreach ($path in $input) {
    $tokens = $null; $errors = $null
    $ast = [System.Management.Automation.Language.Parser]::ParseFile($path, [ref]$tokens, [ref]$errors)
    $code = @($tokens | Where-Object { "$($_.Kind)" -notin 'Comment', 'NewLine', 'EndOfInput', 'LineContinuation' } |
        ForEach-Object { $_.Extent.StartLineNumber..$_.Extent.EndLineNumber } | Sort-Object -Unique)
    $units = @($ast.FindAll($isUnit, $true) | Where-Object { Test-Outer $_ } | ForEach-Object { Get-Unit $_ $code })
    @{ path = $path; code = $code; units = $units }
}
ConvertTo-Json -InputObject @($out) -Depth 5 -Compress
"""


def measure(paths, root):
    """(units, {rel: code lines}) for the PowerShell files in paths, or None without pwsh."""
    if not paths:
        return [], {}
    if not shutil.which("pwsh"):
        return None
    result = subprocess.run(["pwsh", "-NoProfile", "-NonInteractive", "-Command", MEASURE],
                            input="\n".join(map(str, paths)), capture_output=True, text=True, check=True)
    units, lines = [], {}
    for item in json.loads(result.stdout):
        path = pathlib.Path(item["path"])
        rel = path.relative_to(root).as_posix()
        code = set(item["code"])
        lines[rel] = [t if i in code else "" for i, t in enumerate(path.read_text(errors="replace").split("\n"), 1)]
        units.extend({"where": f"{rel}:{u['line']}", "name": u["name"], "loc": u["loc"], "cc": u["cc"],
                      "params": u["params"], "last": u["last"]} for u in item["units"])
    return units, lines
