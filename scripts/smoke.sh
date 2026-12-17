#!/usr/bin/env bash
# Start the app the way the owner would, check it boots cleanly, call /mcp, stop it.
#
#   scripts/smoke.sh               member 4, port 8097
#   SMOKE_MEMBER=0 SMOKE_PORT=8098 scripts/smoke.sh
#
# It always runs against the dev database (mongodb-dev on port 27018, a copy of
# ops data; refresh it with scripts/refresh_dev_db.sh), never ops, so writes made
# while smoking (an agent's set_pick, the user seeder) land in dev. Background
# updater, mock updater, backups and email are off, and MCP dev access is on.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

port="${SMOKE_PORT:-8097}"
member="${SMOKE_MEMBER:-4}"
work=$(mktemp -d)
bin="$work/nfl-app"
log="$work/app.log"

go build -o "$bin" .

# Explicit env wins over .env (godotenv never overrides a variable already set).
ENVIRONMENT=development DB_PORT=27018 DEVEL_DB_PORT=27018 \
  SERVER_PORT="$port" DEVEL_SERVER_PORT="$port" BEHIND_PROXY=false USE_TLS=false \
  BACKGROUND_UPDATER_ENABLED=false MOCK_UPDATER_ENABLED=false BACKUP_ENABLED=false \
  SMTP_HOST= LOG_FILE=false LOG_COLOR=false \
  MCP_DEV_ACCESS=true MCP_DEV_MEMBER_ID="$member" \
  "$bin" >"$log" 2>&1 &
pid=$!
cleanup() { kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; rm -rf "$work"; }
trap cleanup EXIT

for _ in $(seq 1 90); do
  grep -q "Server starting on" "$log" && break
  kill -0 "$pid" 2>/dev/null || break
  sleep 1
done

grep -m1 "Database: " "$log" || true
if ! grep -q "Database: .*:27018/" "$log"; then
  echo "SMOKE FAILED: not connected to the dev database on 27018"; cat "$log"; exit 1
fi
if ! grep -q "Server starting on" "$log"; then
  echo "SMOKE FAILED: server did not start"; cat "$log"; exit 1
fi

# One MCP round trip, as an agent would make it.
url="http://localhost:$port/mcp"
hdr=(-H "Content-Type: application/json" -H "Accept: application/json, text/event-stream")
sid=$(curl -s -D - -o /dev/null "${hdr[@]}" -X POST "$url" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}' \
  | tr -d '\r' | sed -n 's/^[Mm]cp-[Ss]ession-[Ii]d: //p')
curl -s -o /dev/null "${hdr[@]}" -H "Mcp-Session-Id: $sid" -X POST "$url" \
  -d '{"jsonrpc":"2.0","method":"notifications/initialized"}'
# Each read tool once, printing its text summary.
unanswered=""
for tool in get_today list_games get_my_picks get_club_picks get_standings; do
  summary=$(curl -s "${hdr[@]}" -H "Mcp-Session-Id: $sid" -X POST "$url" \
    -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"'"$tool"'","arguments":{}}}' \
    | sed -n 's/.*"type":"text","text":"\([^"]*\)".*/\1/p')
  echo "$tool (member $member): ${summary:-<no answer>}"
  [[ -n "$summary" ]] || unanswered+="$tool returned nothing"$'\n'
done
# Each write tool once, without writing: game 0 is never a game, so each must
# answer with its unknown-game error.
for call in 'set_pick {"game_id":0,"pick_type":"spread","side":"DET"}' 'remove_pick {"game_id":0,"pick_type":"spread"}'; do
  tool=${call%% *}
  summary=$(curl -s "${hdr[@]}" -H "Mcp-Session-Id: $sid" -X POST "$url" \
    -d '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"'"$tool"'","arguments":'"${call#* }"'}}' \
    | sed -n 's/.*"type":"text","text":"\([^"]*\)".*/\1/p')
  echo "$tool on game 0 (member $member): ${summary:-<no answer>}"
  [[ "$summary" == *"is not a game in the"* ]] || unanswered+="$tool did not refuse game 0"$'\n'
done

problems=$(grep -E "ERROR|FATAL|panic" "$log" || true)
echo "== warnings"
grep "WARN" "$log" || echo "none"
if [[ -n "$problems" || -n "$unanswered" ]]; then
  echo "== errors"; [[ -z "$problems" ]] || echo "$problems"; printf '%s' "$unanswered"
  printf '\nSMOKE FAILED\n'; exit 1
fi
printf '\nSMOKE PASSED\n'
