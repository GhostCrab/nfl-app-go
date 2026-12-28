#!/usr/bin/env bash
# Start the app the way the owner would, check it boots cleanly, render the
# dashboard and analytics pages, call /mcp, stop it. Also starts it with no
# database: production must exit, development must fall back to demo mode.
#
#   scripts/smoke.sh               member 4, this checkout's port (below)
#   SMOKE_MEMBER=0 SMOKE_PORT=8098 scripts/smoke.sh
#   SMOKE_WRITES=1 scripts/smoke.sh   also sets and restores one real pick in dev
#   SMOKE_SERVE=1 scripts/smoke.sh    after the checks, leave the app up for a
#                                     browser or agent test until stopped (Ctrl-C).
#                                     Send requests once it prints "serving http://...".
#                                     Templates are read at start, so rerun it after
#                                     editing one: that restarts the app.
#                                     Pages may be framed by the site itself, so an
#                                     agent can view one in a 390px-wide iframe
#   SMOKE_STOP=1 scripts/smoke.sh     stop this checkout's served app, then exit
#   SMOKE_DEV_ACCESS=0 ...            dev access off: /mcp needs a real sign-in,
#                                     so the tool calls are skipped
#
# Each checkout has its own default port, so worktrees smoke side by side: the
# main checkout uses 8097, a linked worktree 8100-8899 from a hash of its path.
# It always runs against the dev database (mongodb-dev on port 27018, a copy of
# ops data; refresh it with scripts/refresh_dev_db.sh), never ops, so writes made
# while smoking (an agent's set_pick, the user seeder) land in dev. Background
# updater, mock updater, backups and email are off, and MCP dev access is on
# unless SMOKE_DEV_ACCESS=0.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

if [[ -n "${SMOKE_PORT:-}" ]]; then
  port=$SMOKE_PORT
elif [[ "$(git rev-parse --git-dir)" == "$(git rev-parse --git-common-dir)" ]]; then
  port=8097
else
  port=$((8100 + $(pwd | cksum | cut -d' ' -f1) % 800))
fi
member="${SMOKE_MEMBER:-4}"
dev_access=true
[[ "${SMOKE_DEV_ACCESS:-1}" == 0 ]] && dev_access=false
frames=false
[[ "${SMOKE_SERVE:-}" == 1 ]] && frames=true

# A smoke run stopped from outside (its shell killed, not Ctrl-C) skips its
# cleanup and leaves its app holding the port. The pid file names that app;
# stop it here, and only if it is still a smoke binary, so a rerun is a restart.
# The git dir is per checkout, so this never stops another worktree's app.
pidfile="$(git rev-parse --git-dir)/nfl-smoke-$port.pid" # same path from any shell, never committed
smoke_app_alive() { # kind pid: is that process still an nfl-app binary?
  if [[ $1 == win ]]; then
    tasklist //FI "PID eq $2" //FO CSV //NH 2>/dev/null | grep -qi '^"nfl-app'
  else
    ps -p "$2" -o comm= 2>/dev/null | grep -q nfl-app
  fi
}
if [[ -f "$pidfile" ]]; then
  read -r old_kind old_pid <"$pidfile" || true
  if [[ -n "${old_pid:-}" ]] && smoke_app_alive "$old_kind" "$old_pid"; then
    if [[ $old_kind == win ]]; then taskkill //PID "$old_pid" //F >/dev/null; else kill "$old_pid"; fi
    for _ in $(seq 1 20); do smoke_app_alive "$old_kind" "$old_pid" || break; sleep 0.25; done
    echo "stopped the previous smoke app (pid $old_pid) on port $port"
  fi
  rm -f "$pidfile"
fi
if [[ "${SMOKE_STOP:-}" == 1 ]]; then
  echo "no smoke app left on port $port"
  exit 0
fi

work=$(mktemp -d)
bin="$work/nfl-app"
log="$work/app.log"
go build -o "$bin" .

# Explicit env wins over .env (godotenv never overrides a variable already set).
# SERVER_HOST=127.0.0.1: smoke only calls localhost, and a loopback listener
# doesn't raise a Windows Firewall prompt for each new temp binary.
ENVIRONMENT=development DB_PORT=27018 DEVEL_DB_PORT=27018 SERVER_HOST=127.0.0.1 \
  SERVER_PORT="$port" DEVEL_SERVER_PORT="$port" BEHIND_PROXY=false USE_TLS=false \
  BACKGROUND_UPDATER_ENABLED=false MOCK_UPDATER_ENABLED=false BACKUP_ENABLED=false \
  SMTP_HOST= LOG_FILE=false LOG_COLOR=false \
  MCP_DEV_ACCESS="$dev_access" MCP_DEV_MEMBER_ID="$member" DEV_SAME_ORIGIN_FRAMES="$frames" \
  "$bin" >"$log" 2>&1 &
pid=$!
echo "posix $pid" >"$pidfile"
cleanup() { kill "$pid" 2>/dev/null || true; wait 2>/dev/null || true; rm -rf "$work" "$pidfile"; }
trap cleanup EXIT

# With no database (nothing listens on port 1), production must exit so systemd
# retries, and development falls back to demo mode. Each takes the app's 10 s
# database timeout, so they run beside the other checks; results are read below.
without_database() { # environment
  local status=0
  ENVIRONMENT="$1" DB_HOST=127.0.0.1 DB_PORT=1 DEVEL_DB_PORT=1 SERVER_HOST=127.0.0.1 \
    SERVER_PORT=0 DEVEL_SERVER_PORT=0 BEHIND_PROXY=false USE_TLS=false MCP_DEV_ACCESS=false \
    DEV_SAME_ORIGIN_FRAMES=false JWT_SECRET=smoke SMTP_HOST= LOG_FILE=false LOG_COLOR=false \
    timeout 15 "$bin" >"$work/no-db-$1.log" 2>&1 || status=$?
  echo "$status" >"$work/no-db-$1.status"
}
without_database production &
no_db_production=$!
without_database development &
no_db_development=$!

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

# On Windows, $pid is Git Bash's wrapper, not the app, and killing the shell
# leaves the app running. Record the Windows pid that owns the port instead.
if command -v netstat >/dev/null && command -v tasklist >/dev/null; then
  for _ in $(seq 1 20); do
    winpid=$(netstat -ano 2>/dev/null | grep -E "127\.0\.0\.1:$port +[^ ]+ +LISTENING" | awk '{print $NF}' | head -1)
    [[ -n "$winpid" ]] && break
    sleep 0.25
  done
  if [[ -n "${winpid:-}" ]] && smoke_app_alive win "$winpid"; then echo "win $winpid" >"$pidfile"; fi
fi

url="http://localhost:$port/mcp"
hdr=(-H "Content-Type: application/json" -H "Accept: application/json, text/event-stream")
unanswered=""
if [[ "$dev_access" == false ]]; then
  # Without dev access an unauthenticated agent must be pointed at sign-in.
  status=$(curl -s -o /dev/null -w '%{http_code}' "${hdr[@]}" -X POST "$url" \
    -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}')
  echo "/mcp without a token (dev access off): $status"
  [[ "$status" == 401 ]] || unanswered+="/mcp without a token answered $status, not 401"$'\n'
else
# One MCP round trip, as an agent would make it.
sid=$(curl -s -D - -o /dev/null "${hdr[@]}" -X POST "$url" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}' \
  | tr -d '\r' | sed -n 's/^[Mm]cp-[Ss]ession-[Ii]d: //p')
curl -s -o /dev/null "${hdr[@]}" -H "Mcp-Session-Id: $sid" -X POST "$url" \
  -d '{"jsonrpc":"2.0","method":"notifications/initialized"}'
# Each read tool once, printing its text summary.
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

# SMOKE_WRITES=1: one real write round trip on dev through the adapter and
# PickService. Set an over pick on the week's first unstarted game, check
# get_my_picks shows it, then put the member's pick back as it was.
if [[ "${SMOKE_WRITES:-}" == 1 ]]; then
  # mcp <tool> <arguments JSON> prints the call's result JSON.
  mcp() {
    curl -s "${hdr[@]}" -H "Mcp-Session-Id: $sid" -X POST "$url" \
      -d '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"'"$1"'","arguments":'"$2"'}}' \
      | python -c 'import sys,json
body=sys.stdin.read(); lines=[l[5:] for l in body.splitlines() if l.startswith("data:")]
print(json.dumps(json.loads(lines[0] if lines else body).get("result",{})))'
  }
  # field <python expression over r, the result JSON> reads one value from stdin.
  field() { python -c 'import sys,json; r=json.load(sys.stdin); print('"$1"')'; }

  game=$(mcp list_games '{}' | field 'next((g["game_id"] for g in r["structuredContent"]["games"] if g["state"]=="scheduled"), "")')
  if [[ -z "$game" ]]; then
    echo "writes: skipped, no unstarted game in the current week"
  else
    set_reply=$(mcp set_pick '{"game_id":'"$game"',"pick_type":"over_under","side":"over"}')
    action=$(field 'r["structuredContent"]["action"]' <<<"$set_reply")
    before=$(field '(r["structuredContent"].get("previous") or {}).get("side","")' <<<"$set_reply")
    echo "writes: set_pick over on game $game: $action (before: ${before:-none})"
    shown=$(mcp get_my_picks '{}' | field 'any(p["game_id"]=='"$game"' and p["pick_type"]=="over_under" and p["side"]=="over" for d in r["structuredContent"]["game_days"] for p in d["picks"])')
    [[ "$shown" == True ]] || unanswered+="get_my_picks did not show the over just set on game $game"$'\n'
    case "$action:$before" in
      created:) restore=$(mcp remove_pick '{"game_id":'"$game"',"pick_type":"over_under"}') ;;
      changed:*) restore=$(mcp set_pick '{"game_id":'"$game"',"pick_type":"over_under","side":"'"$before"'"}') ;;
      *) restore='{"structuredContent":{"action":"nothing to restore"}}' ;;
    esac
    echo "writes: restored: $(field 'r["structuredContent"]["action"]' <<<"$restore")"
    [[ "$action" == created || "$action" == changed || "$action" == unchanged ]] || unanswered+="set_pick on game $game answered $action"$'\n'
  fi
fi
fi # dev access

# Pages render, signed out. A template error is caught twice: the page stops
# short of </html>, and the handler logs it as an ERROR (checked below).
for page in "/" "/?season=2023&week=1" "/analytics" "/analytics?season=2023" "/analytics?season=2025&week=1" "/analytics?season=2025&week=9" "/analytics?season=2025&week=final" "/analytics?season=2025&week=9&sort=club"; do
  body=$(curl -s -w '\n%{http_code}' "http://localhost:$port$page")
  status=${body##*$'\n'}
  if [[ "$status" == 200 && "$body" == *"</html>"* ]]; then
    echo "page $page: rendered"
  else
    echo "page $page: $status, $([[ "$body" == *"</html>"* ]] && echo complete || echo incomplete)"
    unanswered+="page $page did not render completely (status $status)"$'\n'
  fi
done
# The dashboard's week switch: HTMX asks for the dashboard content alone.
status=$(curl -s -o /dev/null -w '%{http_code}' -H "HX-Request: true" "http://localhost:$port/?season=2023&week=18")
echo "dashboard week switch (HTMX): $status"
[[ "$status" == 200 ]] || unanswered+="the dashboard's HTMX week switch answered $status"$'\n'

# Agent sign-in: the metadata an agent host discovers, and a 401 pointing at it
# for a token the app never issued (dev access only covers requests without one).
issuer=$(curl -s "http://localhost:$port/.well-known/oauth-authorization-server" \
  | sed -n 's/.*"issuer":"\([^"]*\)".*/\1/p')
echo "sign-in metadata issuer: ${issuer:-<none>}"
[[ "$issuer" == "http://localhost:$port" ]] || unanswered+="authorization server metadata missing or wrong issuer"$'\n'
challenge=$(curl -s -D - -o /dev/null "${hdr[@]}" -H "Authorization: Bearer not-a-real-token" -X POST "$url" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}' \
  | tr -d '\r' | sed -n 's/^[Ww]ww-[Aa]uthenticate: //p')
echo "bogus token challenge: ${challenge:-<none>}"
[[ "$challenge" == *"resource_metadata=\"http://localhost:$port/.well-known/oauth-protected-resource/mcp\""* ]] \
  || unanswered+="a bogus token did not get a 401 pointing at the resource metadata"$'\n'
# The account page ("Connected agents") sends a signed-out browser to sign in.
account=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "http://localhost:$port/account")
echo "signed-out account page: $account"
[[ "$account" == "303 http://localhost:$port/login?next=/account" ]] \
  || unanswered+="a signed-out /account did not redirect to the login page"$'\n'

# The two starts without a database, begun above.
wait "$no_db_production" "$no_db_development"
status=$(cat "$work/no-db-production.status")
if [[ "$status" == 1 ]] && grep -q "exiting to be restarted" "$work/no-db-production.log"; then
  echo "no database, production: exits for a restart"
else
  echo "no database, production: status $status"
  unanswered+="production without a database did not exit for a restart (status $status)"$'\n'
fi
if grep -q "Demo server starting on" "$work/no-db-development.log"; then
  echo "no database, development: demo mode"
else
  echo "no database, development: no demo mode"
  unanswered+="development without a database did not start demo mode"$'\n'
fi

# Agent sign-in's own log: approvals, revokes, and agent hosts the hourly
# prune deleted at boot, which previews what a deploy does to ops.
echo "== sign-in log"
grep "agentauth:" "$log" || echo "none"

# None of the three starts above logs the seeded members' password (DefaultPassword
# in services/user_seeder.go). Starts behind the proxy or with TLS aren't run here.
if grep -h "password123" "$log" "$work"/no-db-*.log; then
  unanswered+="the log shows the seeded members' default password"$'\n'
fi

problems=$(grep -E "ERROR|FATAL|panic" "$log" || true)
echo "== warnings"
grep "WARN" "$log" || echo "none"
if [[ -n "$problems" || -n "$unanswered" ]]; then
  echo "== errors"; [[ -z "$problems" ]] || echo "$problems"; printf '%s' "$unanswered"
  printf '\nSMOKE FAILED\n'; exit 1
fi
printf '\nSMOKE PASSED\n'

if [[ "${SMOKE_SERVE:-}" == 1 ]]; then
  # Ctrl-C runs the cleanup trap. Killing this shell from outside does not, so
  # the next run on this port stops the app (see the pid file above).
  echo "serving http://localhost:$port (dev database, dev access $dev_access)"
  echo "stop: Ctrl-C here, or SMOKE_STOP=1 scripts/smoke.sh; rerun to restart"
  echo "phone width: frame a page in a 390px iframe on this origin (same-origin frames are on)"
  echo "agent test: claude mcp add --transport http parlay-local $url"
  wait "$pid"
fi
