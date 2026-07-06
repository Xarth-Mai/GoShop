#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
SEED_DIR="${PROJECT_ROOT}/sql/seed"
. "${SCRIPT_DIR}/pg.sh"

seed_one() {
  local db="$1"
  local file="$2"
  echo "seed ${db} <- ${file}"
  pg_psql "${db}" < "${SEED_DIR}/${file}"
}

seed_one goshop_user user.sql
seed_one goshop_product product.sql
seed_one goshop_inventory inventory.sql
seed_one goshop_promotion promotion.sql
seed_one goshop_order order.sql
seed_one goshop_cart cart.sql
seed_one goshop_scheduler scheduler.sql

if command -v valkey-cli >/dev/null 2>&1; then
  valkey-cli --no-auth-warning mset \
    seckill:stock:1 87 \
    seckill:stock:2 50 \
    seckill:stock:3 20 \
    seckill:stock:21 100 \
    seckill:stock:22 100 >/dev/null
elif command -v redis-cli >/dev/null 2>&1; then
  redis-cli --no-auth-warning mset \
    seckill:stock:1 87 \
    seckill:stock:2 50 \
    seckill:stock:3 20 \
    seckill:stock:21 100 \
    seckill:stock:22 100 >/dev/null
fi
