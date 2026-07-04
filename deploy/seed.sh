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
seed_one goshop_payment payment.sql
seed_one goshop_aftersale aftersale.sql
seed_one goshop_cart cart.sql
seed_one goshop_scheduler scheduler.sql
