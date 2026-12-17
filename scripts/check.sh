#!/usr/bin/env bash
# The repo's one check command. Run before committing; the pre-commit hook runs it too.
#
#   scripts/check.sh            check .go files changed against HEAD: staged, unstaged or untracked
#   scripts/check.sh --staged   check only what is staged (what the hook uses)
#
# Enable the hook once per clone:  git config core.hooksPath .githooks
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

fail=0
step() { printf '\n== %s\n' "$1"; }

if [[ "${1:-}" == "--staged" ]]; then
  changed=$(git diff --cached --name-only --diff-filter=ACMR -- '*.go')
  test_files=$(git ls-files '*_test.go')
else
  # New files count too, so a package that isn't staged yet is still tested and formatted.
  changed=$( { git diff HEAD --name-only --diff-filter=ACMR -- '*.go'; git ls-files --others --exclude-standard -- '*.go'; } | sort -u)
  test_files=$(git ls-files --cached --others --exclude-standard -- '*_test.go')
fi

step "build (root package)"
out_dir=$(mktemp -d)
trap 'rm -rf "$out_dir"' EXIT
go build -o "$out_dir/nfl-app" . || fail=1

step "test (every package with tests; cmd/, scripts/, interfaces/ are permanently broken and skipped)"
test_pkgs=$(echo "$test_files" | xargs -r -n1 dirname | sort -u \
  | grep -v -E '^(cmd|scripts|interfaces)(/|$)' | sed 's|^|./|')
if [[ -n "$test_pkgs" ]]; then
  # shellcheck disable=SC2086
  go test $test_pkgs || fail=1
else
  echo "no test packages"
fi

step "gofmt (changed .go files only; many legacy files predate gofmt)"
if [[ -n "$changed" ]]; then
  # shellcheck disable=SC2086
  unformatted=$(gofmt -l $changed || true)
  if [[ -n "$unformatted" ]]; then
    echo "run gofmt -w on:"; echo "$unformatted"; fail=1
  else
    echo "ok"
  fi
else
  echo "no changed .go files"
fi

step "no imports of the dead interfaces/ package"
if git grep -n '"nfl-app-go/interfaces"' -- '*.go' ':!interfaces/'; then
  echo "interfaces/ does not compile and is not a contract; depend on concrete services or a port defined where it is consumed"
  fail=1
else
  echo "ok"
fi

if [[ $fail -ne 0 ]]; then
  printf '\nCHECK FAILED\n'; exit 1
fi
printf '\nCHECK PASSED\n'
