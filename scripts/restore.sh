#!/usr/bin/env bash
# Restores a backup, compares it with what was saved, and hides members who deleted
# their account after the backup was made.
# Usage: scripts/restore.sh FOLDER [options]
#
# With no options it creates a NEW database and a NEW bucket beside the current ones and
# never touches those. To restore somewhere else, set TARGET_DATABASE_URL and
# TARGET_S3_BUCKET, and any other TARGET_S3_* that differs from S3_*.
#
#   --database-only    leave the stored files alone
#   --overwrite        replace everything in TARGET_DATABASE_URL, which must be set. Stop
#                      the api and worker first. A bucket that holds files is always refused.
#   --no-old-database  the old database is lost, so its list of deleted accounts cannot be
#                      read. Afterwards run `alter deletions check-sign-ins`.
#   --allow-old        accept a backup older than 29 days
#
# DATABASE_URL and S3_* describe the current stack, as in backup.sh.
set -euo pipefail
. "$(dirname "$0")/backup-common.sh"

folder= files=1 overwrite= old=1 aged=
for arg in "$@"; do
  case $arg in
    --database-only) files= ;;
    --overwrite) overwrite=1 ;;
    --no-old-database) old= ;;
    --allow-old) aged=1 ;;
    -*) stop "Unknown option: $arg" ;;
    *) [ -z "$folder" ] || stop "Give one backup folder."; folder=$arg ;;
  esac
done
[ -n "$folder" ] || stop "Usage: scripts/restore.sh FOLDER [--database-only] [--overwrite] [--no-old-database] [--allow-old]"
folder=$(cd "$folder" 2>/dev/null && pwd) || stop "That backup folder does not exist."
for f in database.dump tables.tsv manifest objects.jsonl; do
  [ -f "$folder/$f" ] || stop "This is not a complete backup: $f is missing."
done
manifest() { awk -F '\t' -v k="$1" '$1 == k {print $2}' "$folder/manifest"; }
if [ -z "$aged" ] && [ $(($(date +%s) - $(manifest created_epoch))) -gt $((29 * 86400)) ]; then
  stop "This backup is older than 29 days. The list of deleted accounts is kept for 30 days, so members who left could come back. If you must use it, add --allow-old and run \`alter deletions check-sign-ins\` afterwards."
fi

scratch=$(mktemp -d)
created=
cleanup() {
  status=$?
  rm -rf "$scratch"
  if [ $status -ne 0 ] && [ -n "$created" ]; then
    CREATED=$created in_db "$current" -e CREATED <<'SCRIPT' || true
psql -X -q -d "$DB_URL" -c "DROP DATABASE IF EXISTS \"$CREATED\" WITH (FORCE)"
SCRIPT
    echo "The restore did not finish. The new database $created was removed again." >&2
  fi
}
trap cleanup EXIT

current=$(setting DATABASE_URL)
for v in S3_ENDPOINT S3_REGION S3_BUCKET S3_ACCESS_KEY_ID S3_SECRET_ACCESS_KEY S3_URL_STYLE; do
  target=TARGET_$v
  value=${!target:-$(setting "$v")}
  export "$v=$value"
done
stamp=$(date -u +%Y%m%d%H%M%S)
if [ -n "${TARGET_DATABASE_URL:-}" ]; then
  [ -z "$files" ] || [ -n "${TARGET_S3_BUCKET:-}" ] || stop "Set TARGET_S3_BUCKET too, or add --database-only."
  target=$TARGET_DATABASE_URL
else
  [ -z "$overwrite" ] || stop "--overwrite needs TARGET_DATABASE_URL, so that it is clear what will be replaced."
  export S3_BUCKET=${TARGET_S3_BUCKET:-alter-restore-$stamp}
fi

# Read before anything changes: the target may be this same database.
: > "$scratch/deletions.tsv"
if [ -n "$old" ]; then
  echo "Reading accounts deleted since the backup."
  SOURCE=$(manifest source) in_db "$current" -e SOURCE > "$scratch/deletions.tsv" <<'SCRIPT' || stop "The list of deleted accounts could not be read. DATABASE_URL must be the database this backup was made from. If it is lost, add --no-old-database."
set -euo pipefail
run() { psql -X -q -At -F $'\t' -v ON_ERROR_STOP=1 -v VERBOSITY=terse -d "$DB_URL" "$@"; }
here=$(run -c "SELECT system_identifier || '/' || (SELECT oid FROM pg_database WHERE datname = current_database()) FROM pg_control_system()")
[ "$here" = "$SOURCE" ] || { echo "This is a different database." >&2; exit 1; }
run -c "SELECT auth_subject, to_char(requested_at AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS\"Z\"') FROM account_deletions"
SCRIPT
fi

[ -z "$files" ] || in_files empty || stop "Choose an empty or new bucket. Nothing was changed."

if [ -z "${TARGET_DATABASE_URL:-}" ]; then
  fresh=alter_restore_$stamp
  CREATE=$fresh in_db "$current" -e CREATE <<'SCRIPT'
psql -X -q -v ON_ERROR_STOP=1 -d "$DB_URL" -c "CREATE DATABASE \"$CREATE\" TEMPLATE template0"
SCRIPT
  created=$fresh
  query=${current#*\?}; [ "$query" != "$current" ] || query=
  base=${current%%\?*}
  target=${base%/*}/$fresh${query:+?$query}
fi

echo "Restoring the database."
OVERWRITE=$overwrite in_db "$target" -v "$folder:/backup:ro" -e OVERWRITE <<'SCRIPT'
set -euo pipefail
run() { psql -X -q -At -v ON_ERROR_STOP=1 -v VERBOSITY=terse -d "$DB_URL" "$@"; }
tables=$(run -c "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE c.relkind IN ('r', 'v', 'm', 'S') AND n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg\\_%'
    AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')")
if [ "$tables" -gt 0 ]; then
  [ -n "$OVERWRITE" ] || { echo "The target database is not empty. Nothing was changed. Add --overwrite to replace it." >&2; exit 1; }
  busy=$(run -c "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND application_name = 'alter'")
  [ "$busy" -eq 0 ] || { echo "Say Hi For Me is still connected to the target database. Stop the api and worker first. Nothing was changed." >&2; exit 1; }
fi
# Keep the owners only where the same roles exist, as on the local stack.
owners=$(pg_restore -l /backup/database.dump | awk '!/^;/ {print $NF}' | sort -u | grep -vxE 'pg_database_owner|-' || true)
known=1
for o in $owners; do
  [ "$(printf '%s' "SELECT count(*) FROM pg_roles WHERE rolname = :'o';" | run -v o="$o")" = 1 ] || known=
done
flags=()
[ -n "$known" ] || flags=(--no-owner --no-privileges)
# Written out first, so that a damaged backup stops here and not half way.
pg_restore ${flags[@]+"${flags[@]}"} --file=/tmp/restore.sql /backup/database.dump
{
  # An empty schema, such as "auth" on a new local stack, would collide with the backup's.
  schemas=$(cut -d. -f1 /backup/tables.tsv | sort -u)
  [ "$tables" -gt 0 ] || schemas=$(printf '%s\n' "$schemas" | grep -vx public || true)
  [ -z "$schemas" ] || printf '%s\n' "$schemas" | sed 's/.*/DROP SCHEMA IF EXISTS "&" CASCADE;/'
  [ "$tables" -eq 0 ] || echo 'CREATE SCHEMA public; GRANT USAGE ON SCHEMA public TO PUBLIC;'
  cat /tmp/restore.sql
} | run --single-transaction > /dev/null
SCRIPT

echo "Comparing every table."
in_db "$target" -e COUNT_TABLES > "$scratch/tables.tsv" <<'SCRIPT'
printf '%s \\gexec\n' "$COUNT_TABLES" | psql -X -q -At -F $'\t' -v ON_ERROR_STOP=1 -v VERBOSITY=terse -d "$DB_URL"
SCRIPT
diff "$folder/tables.tsv" "$scratch/tables.tsv" || stop "The row counts differ from the backup. < is the backup, > is the restored database."
echo "$(wc -l < "$scratch/tables.tsv" | tr -d ' ') tables have the same number of rows as the backup, $(awk -F '\t' '{n += $2} END {print n}' "$scratch/tables.tsv") rows in all."

if [ -n "$files" ]; then
  echo "Restoring the stored files."
  in_files load "$folder"
  in_files check "$folder"
fi

echo "Applying account deletions made since the backup."
DATABASE_URL=$target docker run --rm -i --network "$NETWORK" --read-only --cap-drop ALL -e DATABASE_URL \
  "$API_IMAGE" deletions reapply < "$scratch/deletions.tsv"

created=
echo
echo "Restore complete."
[ -z "${fresh:-}" ] || echo "New database: $fresh (nothing uses it yet)"
[ -z "$files" ] || echo "Bucket: $S3_BUCKET"
[ -n "$old" ] || echo "NOT DONE: deleted accounts are not checked yet. Run \`alter deletions check-sign-ins\` against this database before you start the api."
echo "Start the worker with real settings only when this becomes the live database: it sends queued emails and erases sign-ins."
