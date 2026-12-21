#!/usr/bin/env bash
# Make a linked worktree ready to build, check and smoke, for tickets built side by side.
#
#   scripts/worktree.sh <branch> [base]   ../nfl-wt-<branch> on a new <branch> from base (default HEAD)
#
# It copies .env, which smoke reads and git ignores. Each worktree smokes on its
# own port (scripts/smoke.sh). Remove one with: git worktree remove ../nfl-wt-<branch>
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

branch=${1:?usage: scripts/worktree.sh <branch> [base]}
base=${2:-HEAD}
dir="../nfl-wt-$branch"

git worktree add -b "$branch" "$dir" "$base"
cp .env "$dir/.env"
echo "ready: $(cd "$dir" && pwd) on $branch from $base"
