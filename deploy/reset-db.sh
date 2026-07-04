#!/usr/bin/env bash
set -euo pipefail

YES=0
for arg in "$@"; do
  case "${arg}" in
    --yes) YES=1 ;;
    *) echo "unknown argument: ${arg}" >&2; exit 2 ;;
  esac
done

if [ "${YES}" -ne 1 ]; then
  echo "refusing to reset GoShop databases without --yes" >&2
  exit 2
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
. "${SCRIPT_DIR}/pg.sh"

for db in "${DB_NAMES[@]}"; do
  echo "drop database ${db}"
  pg_psql "${PGDATABASE}" -v db="${db}" <<'SQL'
SELECT format('DROP DATABASE IF EXISTS %I WITH (FORCE)', :'db') \gexec
SQL
done

"${SCRIPT_DIR}/init-db.sh"
