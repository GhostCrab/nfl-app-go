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

step "test (every package with tests)"
# Database-backed tests run against the local test Mongo (README "Running tests")
# and skip themselves when it is down.
test_pkgs=$(echo "$test_files" | xargs -r -n1 dirname | sort -u | sed 's|^|./|')
if [[ -n "$test_pkgs" ]]; then
  # shellcheck disable=SC2086
  go test $test_pkgs || fail=1
  if [[ -z "${NFL_TEST_MONGO_URI:-}" ]] && ! (exec 3<>/dev/tcp/localhost/27019) 2>/dev/null; then
    echo "NOTE: test Mongo not reachable on localhost:27019, database-backed tests skipped (see README \"Running tests\")"
  fi
else
  echo "no test packages"
fi

step "the live recorder's Python tests (only when scripts/live_recorder changed)"
if [[ "${1:-}" == "--staged" ]]; then
  recorder=$(git diff --cached --name-only -- scripts/live_recorder)
else
  recorder=$(git status --porcelain -- scripts/live_recorder)
fi
if [[ -z "$recorder" ]]; then
  echo "unchanged"
elif python -B -W ignore -m unittest discover -s scripts/live_recorder -p '*_test.py'; then
  echo "ok"
else
  fail=1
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

step "relative links in agent docs resolve"
broken=""
while IFS= read -r doc; do
  dir=$(dirname "$doc")
  while IFS= read -r target; do
    target=${target%%#*}
    [[ -z "$target" || "$target" =~ ^[a-z]+: ]] && continue
    [[ -e "$dir/$target" ]] || broken+="$doc -> $target"$'\n'
  done < <(grep -o '](\([^)]*\))' "$doc" | sed -E 's/^\]\((.*)\)$/\1/')
done < <(git ls-files --cached --others --exclude-standard -- CLAUDE.md CODING_STANDARDS.md GLOSSARY.md 'docs/**.md' '.scratch/**.md')
if [[ -n "$broken" ]]; then
  echo "broken links (fix the doc that points at a moved or deleted file):"; printf '%s' "$broken"; fail=1
else
  echo "ok"
fi

step "paths named in agent docs exist"
# A backticked path (ending in / or a source extension) resolves from the repo root,
# from the doc's folder, or as the tail of a tracked file's path (`partials/games.html`).
all_files=$(git ls-files --cached --others --exclude-standard)
# Named but not expected to exist: a feature's issue map.
named_only='^map\.md$'
stale=""
while IFS= read -r doc; do
  dir=$(dirname "$doc")
  while IFS= read -r p; do
    [[ "$p" =~ $named_only || -e "$p" || -e "$dir/$p" ]] && continue
    git check-ignore -q -- "$p" && continue # ignored (backups/): absent from a fresh worktree
    grep -qF -- "/$p" <<<"$all_files" && continue
    stale+="$doc: $p"$'\n'
  done < <(grep -o '`[^` ]*`' "$doc" | tr -d '`' \
    | grep -E '(/$|\.(go|md|sh|html|py|mutations)$)' \
    | grep -v -E '^(/|\.[a-z]+$|[a-z]+:)|[*<]' | sort -u)
done < <(git ls-files --cached --others --exclude-standard -- CLAUDE.md CODING_STANDARDS.md GLOSSARY.md 'docs/**.md')
if [[ -n "$stale" ]]; then
  echo "paths that no longer exist (update the doc that names a moved or deleted file):"; printf '%s' "$stale"; fail=1
else
  echo "ok"
fi

step "CLAUDE.md stays small"
# It loads into every session. docs/agents/ticket-workflow.md says who raises this limit.
claude_md_limit=7000
if [[ "${1:-}" == "--staged" ]]; then
  claude_md_size=$(git cat-file -s :CLAUDE.md)
else
  claude_md_size=$(wc -c <CLAUDE.md)
fi
if ((claude_md_size > claude_md_limit)); then
  echo "CLAUDE.md is $claude_md_size bytes, over its limit of $claude_md_limit: put facts about the code in comments where the code is (docs/agents/ticket-workflow.md)"; fail=1
else
  echo "ok ($claude_md_size of $claude_md_limit bytes)"
fi

step "the test Mongo's docker command matches in the README and the harness's skip message"
docker_cmd() { grep -o 'docker run -d --name nfl-test-mongo.*--bind_ip_all' "$1" | sort -u; }
if [[ "$(docker_cmd README.md)" == "$(docker_cmd database/mongotest/mongotest.go)" && -n "$(docker_cmd README.md)" ]]; then
  echo "ok"
else
  echo "README.md and database/mongotest/mongotest.go (startHint) carry different docker commands; make them identical"; fail=1
fi

step "README's environment variable table matches config/config.go"
if python scripts/check_env_docs.py; then
  echo "ok"
else
  echo "fix the README.md row (or config/config.go) so each variable's documented default is the code's"; fail=1
fi

step "added lines leave under/over IDs, team lists, Washington's alias and logo URLs to models"
if [[ "${1:-}" == "--staged" ]]; then
  added_diff=$(git diff --cached -U0 --diff-filter=ACMR -- '*.go' '*.html')
else
  added_diff=$( { git diff HEAD -U0 --diff-filter=ACMR -- '*.go' '*.html'
    git ls-files --others --exclude-standard -- '*.go' '*.html' \
      | while IFS= read -r f; do git diff --no-index -U0 /dev/null "$f" || true; done; } )
fi
if python scripts/check_team_codes.py <<<"$added_diff"; then
  echo "guarded"
else
  echo "unguarded: use the models helper named under each line"; fail=1
fi

step "every ticket's mutations still apply (no tests run; scripts/mutate.sh -f runs them)"
mutation_files=$(git ls-files --cached --others --exclude-standard -- '.scratch/**.mutations')
if [[ -z "$mutation_files" ]]; then
  echo "no mutations files"
# shellcheck disable=SC2086
elif scripts/mutate.sh --applies $mutation_files; then
  echo "ok"
else
  echo "a change moved the code these mutations match; update their old and new text, then run scripts/mutate.sh -f on that file"; fail=1
fi

if [[ $fail -ne 0 ]]; then
  printf '\nCHECK FAILED\n'; exit 1
fi
printf '\nCHECK PASSED\n'
