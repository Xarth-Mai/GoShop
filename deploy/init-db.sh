#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
. "${SCRIPT_DIR}/pg.sh"

: "${GOSHOP_DB_OWNER:=${PGUSER}}"

for db in "${DB_NAMES[@]}"; do
  echo "ensure database ${db}"
  pg_psql "${PGDATABASE}" -v db="${db}" -v owner="${GOSHOP_DB_OWNER}" <<'SQL'
SELECT 'CREATE DATABASE ' || quote_ident(:'db')
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'db') \gexec
SELECT format('GRANT ALL PRIVILEGES ON DATABASE %I TO %I', :'db', :'owner') \gexec
SQL
done
