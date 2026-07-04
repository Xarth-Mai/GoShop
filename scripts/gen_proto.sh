#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
PROTO_DIR="${REPO_ROOT}/api/proto"
GEN_DIR="${REPO_ROOT}/api/gen"

export PATH="${PATH}:$(go env GOPATH 2>/dev/null)/bin"

need_tool() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "missing $1" >&2
    echo "install: go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11" >&2
    echo "install: go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2" >&2
    echo "install protoc with your package manager, for example: sudo apt-get install -y protobuf-compiler" >&2
    exit 1
  fi
}

need_tool protoc
need_tool protoc-gen-go
need_tool protoc-gen-go-grpc

rm -rf "${GEN_DIR}"
mkdir -p "${GEN_DIR}"

protoc \
  -I "${PROTO_DIR}" \
  --go_out="${GEN_DIR}" \
  --go_opt=module=GoShop/api/gen \
  --go-grpc_out="${GEN_DIR}" \
  --go-grpc_opt=module=GoShop/api/gen \
  "${PROTO_DIR}"/*.proto
