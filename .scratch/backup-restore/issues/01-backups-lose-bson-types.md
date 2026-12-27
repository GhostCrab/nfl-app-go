# 01: Nightly backups lose BSON types, so a restore inserts broken documents

**What's wrong:** `BackupService.backupCollection` ([services/backup_service.go](../../../services/backup_service.go)) decodes each document into `bson.M` and writes it with Go's plain `encoding/json`. That drops BSON types:

- dates become strings (`"date":"2023-09-08T00:20:00Z"`)
- ObjectIDs become hex strings (`"_id":"68dc75d4c9b3c091763c8371"`)
- integers become JSON numbers

`restoreCollection` reads the file back with plain `encoding/json` into `bson.M` and inserts it after clearing the collection. So a restore writes string dates, string `_id`s and doubles in place of ints. `models.Game.Date` (`time.Time`) can't decode from a BSON string, so after a restore the app can't load games, and `cmd/restore_backup/main.go` has deleted the good data first.

Found 2026-12-16 while seeding the dev database. It was confirmed by reading the code and a current backup file (`/opt/nfl-app/backups/backup_2026-12-16_02-00-03/games.json`). No restore was run.

**Possible fix:** write and read MongoDB Extended JSON (`bson.MarshalExtJSON` / `bson.UnmarshalExtJSON`, canonical mode) instead of `encoding/json`, or switch to `mongodump --archive`. Existing backups would need a one-off converter or would have to be treated as unrestorable. Until then, copy data between instances with `mongodump`/`mongorestore` (as `scripts/refresh_dev_db.sh` does).

**Blocked by:** None

**Status:** needs-triage
