#!/usr/bin/env bash
# Backs up the database and the stored files into a new folder that only you can read.
# Usage: scripts/backup.sh [--keep-days N]
#
# With no settings it backs up the local stack. For another one, set DATABASE_URL and
# S3_ENDPOINT, S3_REGION, S3_BUCKET, S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY.
# BACKUP_DIR changes where backups go. --keep-days also deletes backups older than N
# days from that folder. See docs/operations.md.
set -euo pipefail
. "$(dirname "$0")/backup-common.sh"

keep=
case "$#:${1:-}" in
  0:) ;;
  2:--keep-days) keep=$2; case $keep in '' | *[!0-9]* | 0) stop "--keep-days needs a number of days." ;; esac ;;
  *) stop "Usage: scripts/backup.sh [--keep-days N]" ;;
esac

root=${BACKUP_DIR:-$PWD/backups}
mkdir -p "$root"
root=$(cd "$root" && pwd)
chmod 700 "$root"
# The folder ignores itself, wherever it is.
[ -f "$root/.gitignore" ] || echo '*' > "$root/.gitignore"

name=alter-$(date -u +%Y%m%dT%H%M%SZ)
work=$root/.partial-$name
mkdir "$work"
trap 'rm -rf "$work"' EXIT

database=$(setting DATABASE_URL)
for v in S3_ENDPOINT S3_REGION S3_BUCKET S3_ACCESS_KEY_ID S3_SECRET_ACCESS_KEY S3_URL_STYLE; do
  value=$(setting "$v")
  export "$v=$value"
done

echo "Copying the database."
# One snapshot serves the dump and the counts, so they agree while the product runs.
in_db "$database" -v "$work:/backup" -e COUNT_TABLES <<'SCRIPT'
set -euo pipefail
psql -X -q -At -F $'\t' -v ON_ERROR_STOP=1 -v VERBOSITY=terse -d "$DB_URL" <<SQL
BEGIN ISOLATION LEVEL REPEATABLE READ, READ ONLY;
SELECT pg_export_snapshot() AS snap \gset
\setenv SNAP :snap
\! pg_dump --format=custom --snapshot="\$SNAP" --file=/backup/database.dump --dbname="\$DB_URL"
\if :SHELL_ERROR
  DO \$\$ BEGIN RAISE 'pg_dump failed'; END \$\$;
\endif
\o /backup/tables.tsv
$COUNT_TABLES \gexec
\o /backup/manifest
SELECT 'created_epoch', extract(epoch FROM now())::bigint;
SELECT 'created_at', to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"');
SELECT 'source', system_identifier || '/' || (SELECT oid FROM pg_database WHERE datname = current_database()) FROM pg_control_system();
SELECT 'migrations', count(*) FROM schema_migrations;
COMMIT;
SQL
SCRIPT
[ -s "$work/database.dump" ] && [ -s "$work/tables.tsv" ] || stop "The database copy is incomplete."

# After the database, so that every file the copy mentions was already stored.
echo "Copying the stored files."
in_files save "$work"

mv "$work" "$root/$name"
trap - EXIT
rows=$(awk -F '\t' '{n += $2} END {print n}' "$root/$name/tables.tsv")
echo "Backup complete: $root/$name"
echo "$(wc -l < "$root/$name/tables.tsv" | tr -d ' ') tables, $rows rows, $(du -sh "$root/$name" | cut -f1). It contains personal data: keep it encrypted and private."

if [ -n "$keep" ]; then
  find "$root" -mindepth 1 -maxdepth 1 -type d -name 'alter-*T*Z' -mtime "+$((keep - 1))" ! -name "$name" -print -exec rm -rf {} + |
    sed 's/^/Deleted an old backup: /'
fi
