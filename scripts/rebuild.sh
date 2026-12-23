#!/bin/sh
# Rebuild and restart the app services, one rebuild at a time.
# Usage: scripts/rebuild.sh api   or   scripts/rebuild.sh web   or both.
set -eu
cd "$(dirname "$0")/.."
lock=.git/alter-rebuild.lock
until mkdir "$lock" 2>/dev/null; do
	# A lock older than 15 minutes was left by a run that died.
	find "$lock" -maxdepth 0 -mmin +15 -exec rmdir {} \; 2>/dev/null || true
	echo "Another rebuild is running. Waiting."
	sleep 5
done
trap 'rmdir "$lock"' EXIT INT TERM
docker compose build "$@"
docker compose up -d --wait
