#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

DO_SEED=0
DO_RESET=0
YES=0
PROD=0

for arg in "$@"; do
  case "${arg}" in
    --seed) DO_SEED=1 ;;
    --reset) DO_RESET=1; DO_SEED=1 ;;
    --yes) YES=1 ;;
    --ci) DO_SEED=1 ;;
    --prod) PROD=1 ;;
    *) echo "unknown argument: ${arg}" >&2; exit 2 ;;
  esac
done

if [ "${PROD}" -eq 1 ] && [ "${DO_RESET}" -eq 1 ]; then
  echo "--prod refuses destructive --reset" >&2
  exit 2
fi
if [ "${DO_RESET}" -eq 1 ] && [ "${YES}" -ne 1 ]; then
  echo "--reset requires --yes" >&2
  exit 2
fi
if [ ! -f "${PROJECT_ROOT}/config.yaml" ]; then
  cp "${PROJECT_ROOT}/config.example.yaml" "${PROJECT_ROOT}/config.yaml"
fi

if [ "${DO_RESET}" -eq 1 ]; then
  "${SCRIPT_DIR}/smoke_run.sh" stop || true
  "${SCRIPT_DIR}/reset-db.sh" --yes
else
  "${SCRIPT_DIR}/init-db.sh"
fi

"${SCRIPT_DIR}/build.sh"
"${SCRIPT_DIR}/smoke_run.sh" stop || true
"${SCRIPT_DIR}/smoke_run.sh" start
"${SCRIPT_DIR}/smoke_run.sh" check

if [ "${DO_SEED}" -eq 1 ]; then
  "${SCRIPT_DIR}/seed.sh"
  "${SCRIPT_DIR}/smoke_run.sh" check
fi
