"""Check that README's environment variable table matches config/config.go.

Every variable config.go reads must have a row, every row must name a variable
config.go reads, and each row's default must be the code's default. A default
cell written as *(...)* (required, unset) is documentation only and isn't
compared. Run by scripts/check.sh; prints each mismatch and exits 1 on any.
"""
import re
import sys

config = open("config/config.go", encoding="utf-8").read()
readme = open("README.md", encoding="utf-8").read()

constants = dict(re.findall(r'(\w+)\s*=\s*"([^"]*)"', config))


def code_default(expr):
    expr = expr.strip()
    if expr.startswith('"'):
        return expr.strip('"')
    if expr in constants:
        return constants[expr]
    m = re.fullmatch(r"(\d+)\s*\*\s*time\.(Second|Minute|Hour)", expr)
    if m:
        return m.group(1) + {"Second": "s", "Minute": "m", "Hour": "h"}[m.group(2)]
    return expr  # true, false, numbers


code = {name: code_default(default)
        for name, default in re.findall(r'get(?:Bool|Int|Duration)?Env\("([A-Z_]+)",\s*([^)]+)\)', config)}
docs = dict(re.findall(r"^\| `([A-Z_]+)` \| (.+?) \|", readme, re.MULTILINE))

problems = []
for name, default in sorted(code.items()):
    if name not in docs:
        problems.append(f"{name}: read by config/config.go (default {default!r}) but has no row in README.md's table")
        continue
    cell = docs[name].strip()
    if cell.startswith("*("):
        continue
    if cell.strip("`") != default:
        problems.append(f"{name}: README.md says {cell}, config/config.go defaults to {default!r}")
for name in sorted(set(docs) - set(code)):
    problems.append(f"{name}: README.md documents it, but config/config.go never reads it")

for p in problems:
    print(p)
sys.exit(1 if problems else 0)
