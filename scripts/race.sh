#!/usr/bin/env bash
# Run tests under Go's race detector, in Docker: it needs a C compiler, and the
# detector doesn't start on the owner's Windows PC.
#
#   scripts/race.sh                              handlers and services: SSE, timers, updater
#   scripts/race.sh ./handlers/ -run TestAtReveal   any go test arguments instead
#
# It joins the test Mongo's network (README "Running tests"), so database-backed
# tests run. Go's caches are kept in two Docker volumes between runs.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

mongo=nfl-test-mongo
if [[ "$(docker inspect -f '{{.State.Running}}' "$mongo" 2>/dev/null)" != true ]]; then
  echo "the test Mongo container ($mongo) isn't running: start Docker, then see README \"Running tests\""
  exit 1
fi
[[ $# -gt 0 ]] || set -- ./handlers/ ./services/

# Git Bash would rewrite the container's paths; docker needs the C:/ form of ours.
root=$(pwd -W 2>/dev/null || pwd)
MSYS_NO_PATHCONV=1 exec docker run --rm --network "container:$mongo" \
  -v "$root:/src" -w /src \
  -v nfl-race-gomod:/go/pkg/mod -v nfl-race-gocache:/root/.cache/go-build \
  -e "NFL_TEST_MONGO_URI=mongodb://localhost:27017/?directConnection=true" \
  golang:1.25-bookworm go test -race -count=1 -buildvcs=false "$@"
