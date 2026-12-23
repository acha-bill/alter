# Shared by backup.sh and restore.sh. Needs only Docker and a POSIX userland.
# Secrets travel in environment variables, never in arguments or output.
umask 077
cd "$(dirname "$0")/.."

DB_IMAGE=${DB_IMAGE:-alter-db}    # psql and pg_dump 17
API_IMAGE=${API_IMAGE:-alter-api} # the alter command

stop() { printf '%s\n' "$*" >&2; exit 1; }

command -v docker >/dev/null || stop "Docker is needed."
for image in "$DB_IMAGE" "$API_IMAGE"; do
  docker image inspect "$image" >/dev/null 2>&1 || stop "The image $image is missing. Run: docker compose build db api"
done

# Containers join the local network so that the names db and storage work.
NETWORK=${ALTER_NETWORK:-alter_default}
docker network inspect "$NETWORK" >/dev/null 2>&1 || NETWORK=bridge

# A database from one place with files from another is not a backup.
if [ "${DATABASE_URL:+set}" != "${S3_ENDPOINT:+set}" ]; then
  stop "Set DATABASE_URL and the S3_* variables together, or neither to use the local stack."
fi

# setting NAME prints a value from the environment, or the one compose gives the api.
composed=$(docker compose config api 2>/dev/null) || composed=
setting() {
  if [ -n "${!1:-}" ]; then printf '%s' "${!1}"; return; fi
  [ -n "$composed" ] || stop "The compose settings could not be read."
  printf '%s\n' "$composed" | sed -n "s/^ *$1: //p" | head -1 | sed -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'\$/\1/" -e 's/\$\$/$/g' | tr -d '\n'
}

# in_db URL [docker options] runs the bash script on stdin with $DB_URL. The password
# moves out of the address, where a process list would show it.
in_db() {
  local url=$1 password= rest
  shift
  rest=${url#*://}
  case ${rest%%/*} in
    *:*@*)
      password=${rest%%/*}; password=${password%@*}; password=${password#*:}
      url="${url%%://*}://${rest%%:*}@${rest#*@}"
      password=$(printf '%b' "${password//%/\\x}") ;;
  esac
  { echo 'umask 077'; cat; } | DB_URL=$url PGPASSWORD=$password docker run --rm -i --network "$NETWORK" --user "$(id -u):$(id -g)" \
    -e DB_URL -e PGPASSWORD -e PGOPTIONS='-c client_min_messages=warning' -e HOME=/tmp -e PGCONNECT_TIMEOUT=10 "$@" --entrypoint bash "$DB_IMAGE" -s
}

# in_files MODE [DIR] runs `alter files` with the S3_* variables of this shell.
in_files() {
  local mode=$1 dir=${2:-} mount=()
  [ -z "$dir" ] || mount=(-v "$dir:/backup")
  docker run --rm --network "$NETWORK" --user "$(id -u):$(id -g)" --read-only --cap-drop ALL \
    -e S3_ENDPOINT -e S3_REGION -e S3_BUCKET -e S3_ACCESS_KEY_ID -e S3_SECRET_ACCESS_KEY -e S3_URL_STYLE \
    ${mount[@]+"${mount[@]}"} "$API_IMAGE" files "$mode" ${dir:+/backup}
}

# Counts every table that is not part of an extension, as "schema.table<tab>rows".
COUNT_TABLES="SELECT format('SELECT %L, count(*) FROM %I.%I', n.nspname || '.' || c.relname, n.nspname, c.relname)
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind = 'r' AND n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg\\_%'
  AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')
ORDER BY n.nspname COLLATE \"C\", c.relname COLLATE \"C\""
export COUNT_TABLES
