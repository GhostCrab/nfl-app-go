#!/usr/bin/env bash
# Show that a test guards a rule: apply one literal mutation to a file, run the
# tests, and restore the file whatever happens.
#
#   scripts/mutate.sh <file> <old> <new> [package ...]
#   MUTATE_RUN='TestSetPick' scripts/mutate.sh mcpserver/set_pick.go 'if false {' 'if true {'
#
# <old> must occur exactly once in <file>. Packages default to the file's own
# directory; name others when the guarding tests live elsewhere (for example a
# models change tested from ./mcpserver/). MUTATE_RUN narrows go test -run.
#
# Prints exactly one verdict:
#   KILLED         a test failed (listed): the tests guard this rule. Exit 0.
#   SURVIVED       every test passed: nothing guards it. Exit 1.
#   DID NOT BUILD  the mutation broke compilation, which proves nothing. Exit 2.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

if [[ $# -lt 3 ]]; then
  sed -n '2,16p' "$0"; exit 64
fi
file=$1 old=$2 new=$3; shift 3
pkgs=("$@")
[[ ${#pkgs[@]} -gt 0 ]] || pkgs=("./$(dirname "$file")/")

backup=$(mktemp)
cp "$file" "$backup"
trap 'cp "$backup" "$file"; rm -f "$backup"' EXIT

# Literal, byte-preserving replacement (line endings untouched).
python - "$file" "$old" "$new" <<'EOF'
import sys
path, old, new = sys.argv[1:4]
with open(path, encoding="utf-8", newline="") as f:
    text = f.read()
count = text.count(old)
if count != 1:
    sys.exit(f"mutate: <old> occurs {count} times in {path}; it must occur exactly once")
with open(path, "w", encoding="utf-8", newline="") as f:
    f.write(text.replace(old, new, 1))
EOF

out=$(go test -count=1 -run "${MUTATE_RUN:-.}" "${pkgs[@]}" 2>&1) && status=0 || status=$?
if grep -qE '\[(build|setup) failed\]|^# ' <<<"$out"; then
  echo "DID NOT BUILD"
  grep -vE '^(ok|FAIL|---|=== )' <<<"$out" | head -10
  exit 2
fi
if [[ $status -ne 0 ]]; then
  echo "KILLED"
  grep -E '^\s*--- FAIL' <<<"$out" || true
  exit 0
fi
echo "SURVIVED"
exit 1
