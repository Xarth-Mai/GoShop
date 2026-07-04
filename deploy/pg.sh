#!/usr/bin/env bash

: "${PGHOST:=127.0.0.1}"
: "${PGPORT:=5432}"
: "${PGUSER:=postgres}"
: "${PGPASSWORD:=postgres}"
: "${PGDATABASE:=postgres}"
: "${PG_CONTAINER:=goshop-postgres}"
export PGPASSWORD

DB_NAMES=(
  goshop_user
  goshop_product
  goshop_inventory
  goshop_promotion
  goshop_order
  goshop_payment
  goshop_aftersale
  goshop_cart
  goshop_scheduler
)

pg_psql() {
  local db="$1"
  shift

  if command -v psql >/dev/null 2>&1; then
    psql -v ON_ERROR_STOP=1 -h "${PGHOST}" -p "${PGPORT}" -U "${PGUSER}" -d "${db}" "$@"
    return
  fi

  local container_cmd=""
  if command -v docker >/dev/null 2>&1; then
    container_cmd="docker"
  elif command -v podman >/dev/null 2>&1; then
    container_cmd="podman"
  fi
  if [ -z "${container_cmd}" ]; then
    echo "psql not found; install psql or run a ${PG_CONTAINER} container" >&2
    return 127
  fi

  "${container_cmd}" exec -i -e PGPASSWORD="${PGPASSWORD}" "${PG_CONTAINER}" \
    psql -v ON_ERROR_STOP=1 -U "${PGUSER}" -d "${db}" "$@"
}
