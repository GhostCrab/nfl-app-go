#!/usr/bin/env bash
# Show that a test guards a rule: apply one literal mutation to a file, run the
# tests, and restore the file whatever happens.
#
#   scripts/mutate.sh <file> <old> <new> [package ...]
#   MUTATE_RUN='TestSetPick' scripts/mutate.sh mcpserver/set_pick.go 'if false {' 'if true {'
#   scripts/mutate.sh -f <mutations file>    every mutation a ticket listed
#
# <old> must occur exactly once in <file>. Packages default to the file's own
# directory; name others when the guarding tests live elsewhere (for example a
# models change tested from ./mcpserver/). MUTATE_RUN narrows go test -run.
#
# Prints exactly one verdict:
#   KILLED         a test failed (listed): the tests guard this rule. Exit 0.
#   SURVIVED       every test passed: nothing guards it. Exit 1.
#   DID NOT BUILD  the mutation broke compilation, which proves nothing. Exit 2.
#
# A mutations file (<ticket>.mutations beside the ticket) holds one mutation per
# line, fields separated by tabs: label, file, old, new, then optional packages
# separated by spaces. In old and new, \n is a newline, \t a tab and \\ a
# backslash. Blank lines and lines starting with # are skipped. -f prints one
# verdict per label and exits 1 unless every mutation is KILLED.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

if [[ $# -lt 3 && ( "${1:-}" != "-f" || $# -ne 2 ) ]]; then
  sed -n '2,22p' "$0"; exit 64
fi

# One Python program does the work for both modes. In -f mode the mutation text
# never passes through a command line, where Git Bash started from a Windows
# program would glob-expand it (a lone "{" is mangled).
exec python - "$@" <<'EOF'
import os, re, subprocess, sys

def mutate(file, old, new, pkgs):
    """Apply one mutation, run the tests, restore the file. Returns (verdict, detail lines)."""
    pkgs = pkgs or ["./" + os.path.dirname(file) + "/"]
    with open(file, encoding="utf-8", newline="") as f:
        original = f.read()
    count = original.count(old)
    if count != 1:
        return "NOT APPLIED", [f"<old> occurs {count} times in {file}; it must occur exactly once"]
    try:
        # Literal, byte-preserving replacement (line endings untouched).
        with open(file, "w", encoding="utf-8", newline="") as f:
            f.write(original.replace(old, new, 1))
        run = subprocess.run(["go", "test", "-count=1", "-run", os.environ.get("MUTATE_RUN", "."), *pkgs],
                             capture_output=True, text=True)
    finally:
        with open(file, "w", encoding="utf-8", newline="") as f:
            f.write(original)
    lines = (run.stdout + run.stderr).splitlines()
    if any(re.search(r"\[(build|setup) failed\]", l) or l.startswith("# ") for l in lines):
        return "DID NOT BUILD", [l for l in lines if not re.match(r"(ok|FAIL|---|=== )", l)][:10]
    if run.returncode != 0:
        return "KILLED", [l for l in lines if re.match(r"\s*--- FAIL", l)]
    return "SURVIVED", []

def unescape(s):
    return re.sub(r"\\(.)", lambda m: {"n": "\n", "t": "\t"}.get(m.group(1), m.group(1)), s)

args = sys.argv[1:]
if args[0] != "-f":
    verdict, detail = mutate(args[0], args[1], args[2], args[3:])
    print(verdict, *detail, sep="\n")
    sys.exit({"KILLED": 0, "SURVIVED": 1, "DID NOT BUILD": 2}.get(verdict, 64))

path, failed = args[1], 0
for n, line in enumerate(open(path, encoding="utf-8").read().splitlines(), 1):
    if not line.strip() or line.startswith("#"):
        continue
    fields = line.split("\t")
    if len(fields) not in (4, 5):
        sys.exit(f"{path}:{n}: want label, file, old, new and optional packages separated by tabs")
    pkgs = fields[4].split() if len(fields) == 5 else []
    verdict, detail = mutate(fields[1], unescape(fields[2]), unescape(fields[3]), pkgs)
    print(f"{fields[0]:<44} {verdict}", flush=True)
    if verdict != "KILLED":
        print("".join("    " + l + "\n" for l in detail[:5]), end="", flush=True)
        failed += 1
sys.exit(1 if failed else 0)
EOF
