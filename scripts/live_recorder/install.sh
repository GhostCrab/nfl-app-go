#!/usr/bin/env bash
# Install the live game recorder on the Pi as its own service, apart from the app.
#
#   sudo scripts/live_recorder/install.sh             check every source, then install and start
#   sudo scripts/live_recorder/install.sh --remove    stop and remove it; recordings stay
#
# It waits for each game below, records it, and exits after the last one. It
# never touches the app's service, files or database.
set -euo pipefail

# Week 16, 2026: HOU @ PHI (Thu), GB @ CHI, BUF @ DEN and LAR @ SEA (Fri)
GAMES="401873140 401873141 401873142 401873143"

name=nfl-live-recorder
unit=/etc/systemd/system/$name.service
code=/usr/local/lib/$name
data=/var/lib/$name
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

[[ $EUID -eq 0 ]] || { echo "run it with sudo"; exit 1; }

if [[ "${1:-}" == "--remove" ]]; then
  systemctl disable --now "$name" 2>/dev/null || true
  rm -f "$unit" "$code/record_live.py"
  rmdir "$code" 2>/dev/null || true
  systemctl daemon-reload
  echo "removed. Recordings are still in $data"
  exit 0
fi

owner=${SUDO_USER:?run it with sudo from your own account, which will own the recordings}

# shellcheck disable=SC2086
sudo -u "$owner" python3 "$here/record_live.py" check --games $GAMES \
  || { echo "a source failed its check, so nothing was installed"; exit 1; }

install -D -m 0644 "$here/record_live.py" "$code/record_live.py"
cat > "$unit" <<EOF
[Unit]
Description=Record ESPN and dashboard updates during live games
Wants=network-online.target
After=network-online.target

[Service]
User=$owner
StateDirectory=$name
StateDirectoryMode=0700
ExecStart=/usr/bin/python3 $code/record_live.py record --dir $data --games $GAMES
Restart=on-failure
RestartSec=30
Nice=10
MemoryMax=400M

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable "$name"
systemctl restart "$name"
sleep 3
systemctl is-active --quiet "$name" || { journalctl -u "$name" -n 20 --no-pager; echo "it did not stay running"; exit 1; }
echo "installed and waiting for the first game. Recordings go to $data"
echo "look in on it with: journalctl -u $name -f"
