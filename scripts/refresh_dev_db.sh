#!/usr/bin/env bash
# Refresh the dev database (mongodb-dev, port 27018 on the Pi) with a copy of
# ops data, so scripts/smoke.sh runs against current games and picks.
#
#   scripts/refresh_dev_db.sh
#
# Reads ops with mongodump and replaces dev's copies with mongorestore --drop,
# which runs inside the mongodb-dev container and so can only write to dev.
# The users collection is left out: dev keeps the app's seeded club members
# (password123, when a development start created them), never ops password
# hashes. Credentials are read on the Pi and never leave it.
set -euo pipefail

ssh_bin=ssh
# Git Bash's ssh can't load the owner's key; Windows OpenSSH can.
if [[ -x /c/Windows/System32/OpenSSH/ssh.exe ]]; then
  ssh_bin=/c/Windows/System32/OpenSSH/ssh.exe
fi

"$ssh_bin" -o BatchMode=yes "${PI_HOST:-p5s}" bash -s <<'REMOTE'
set -euo pipefail
DEVPW=$(docker inspect mongodb-dev --format '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^MONGO_INITDB_ROOT_PASSWORD=//p')
OPSPW=$(sudo grep -E '^DB_PASSWORD=' /opt/nfl-app/.env | cut -d= -f2-)
docker exec mongodb mongodump --quiet --archive -u nflapp -p "$OPSPW" --authenticationDatabase nfl_app --db nfl_app --excludeCollection users \
  | docker exec -i mongodb-dev mongorestore --quiet --archive --drop -u admin -p "$DEVPW" --authenticationDatabase admin
docker exec -i mongodb-dev mongosh --quiet -u admin -p "$DEVPW" --authenticationDatabase admin nfl_app \
  --eval 'print("dev nfl_app: " + db.getCollectionNames().sort().map(c => c + "=" + db.getCollection(c).countDocuments()).join(" "))'
REMOTE
