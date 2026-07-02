#!/usr/bin/env bash
# scripts/bootstrap_local_env.sh
# 本地开发与测试环境依赖一键启动及初始化脚本
# 支持自动检测并启动 PostgreSQL, Valkey/Redis, NATS JetStream

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
CONFIG_FILE="${PROJECT_ROOT}/config.yaml"
CONFIG_EXAMPLE="${PROJECT_ROOT}/config.example.yaml"
INIT_SQL="${PROJECT_ROOT}/init.sql"

# 默认配置
DB_PORT=5432
REDIS_PORT=6379
NATS_PORT=4222

DB_USER="postgres"
DB_PASS="postgres"
DB_NAME="goshop"

echo "=== GoShop 本地依赖环境初始化 ==="

# 端口探测函数
check_port() {
    local PORT="$1"
    if command -v nc >/dev/null 2>&1; then
        nc -z 127.0.0.1 "${PORT}" >/dev/null 2>&1
    else
        (echo > "/dev/tcp/127.0.0.1/${PORT}") >/dev/null 2>&1
    fi
}

# 复制配置文件
if [ ! -f "${CONFIG_FILE}" ]; then
    echo "📄 未找到 config.yaml，正在基于 config.example.yaml 复制..."
    cp "${CONFIG_EXAMPLE}" "${CONFIG_FILE}"
    echo "✅ 已生成 config.yaml"
fi

# 检查 Docker 是否可用
DOCKER_CMD=""
if command -v docker &> /dev/null; then
    DOCKER_CMD="docker"
elif command -v podman &> /dev/null; then
    DOCKER_CMD="podman"
fi

# 1. 启动/检查 PostgreSQL
echo "🔍 检查 PostgreSQL (端口: ${DB_PORT})..."
if check_port "${DB_PORT}"; then
    echo "✅ PostgreSQL 已在运行。"
else
    if [ -n "${DOCKER_CMD}" ]; then
        echo "🚀 未检测到 PostgreSQL，正在通过 Docker 启动..."
        # 移除已有的同名停止容器
        ${DOCKER_CMD} rm -f goshop-postgres >/dev/null 2>&1 || true
        ${DOCKER_CMD} run -d --name goshop-postgres \
            -e POSTGRES_PASSWORD="${DB_PASS}" \
            -e POSTGRES_DB="${DB_NAME}" \
            -p "${DB_PORT}:5432" \
            docker.io/library/postgres:16-alpine
    else
        echo "❌ 错误: PostgreSQL 未运行 (端口 ${DB_PORT})，且本地未找到 Docker/Podman，无法自动启动。"
        echo "💡 请手动启动 PostgreSQL 并在 config.yaml 中配置连接。"
        exit 1
    fi
fi

# 2. 启动/检查 Redis/Valkey
echo "🔍 检查 Redis/Valkey (端口: ${REDIS_PORT})..."
if check_port "${REDIS_PORT}"; then
    echo "✅ Redis/Valkey 已在运行。"
else
    if [ -n "${DOCKER_CMD}" ]; then
        echo "🚀 未检测到 Redis/Valkey，正在通过 Docker 启动..."
        ${DOCKER_CMD} rm -f goshop-valkey >/dev/null 2>&1 || true
        ${DOCKER_CMD} run -d --name goshop-valkey \
            -p "${REDIS_PORT}:6379" \
            docker.io/valkey/valkey:8-alpine
    else
        echo "❌ 错误: Redis/Valkey 未运行 (端口 ${REDIS_PORT})，且本地未找到 Docker/Podman，无法自动启动。"
        echo "💡 请手动启动 Redis/Valkey 并在 config.yaml 中配置连接。"
        exit 1
    fi
fi

# 3. 启动/检查 NATS JetStream
echo "🔍 检查 NATS JetStream (端口: ${NATS_PORT})..."
if check_port "${NATS_PORT}"; then
    echo "✅ NATS JetStream 已在运行。"
else
    if [ -n "${DOCKER_CMD}" ]; then
        echo "🚀 未检测到 NATS JetStream，正在通过 Docker 启动..."
        ${DOCKER_CMD} rm -f goshop-nats >/dev/null 2>&1 || true
        ${DOCKER_CMD} run -d --name goshop-nats \
            -p "${NATS_PORT}:4222" \
            docker.io/library/nats:2.10-alpine \
            -js
    else
        if command -v nats-server &> /dev/null; then
            echo "✅ 本地存在 nats-server 命令，无需 Docker，稍后将由 smoke_run.sh 自动拉起。"
        else
            echo "❌ 错误: NATS JetStream 未运行 (端口 ${NATS_PORT})，且未找到 Docker/Podman 或本地 nats-server，无法自动启动。"
            echo "💡 请安装并启动 NATS 并带上 -js 参数启用 JetStream。"
            exit 1
        fi
    fi
fi

# 等待服务完全就绪
echo "⏳ 等待依赖服务就绪..."
for i in {1..30}; do
    DB_UP=0
    REDIS_UP=0
    NATS_UP=0

    if check_port "${DB_PORT}"; then DB_UP=1; fi
    if check_port "${REDIS_PORT}"; then REDIS_UP=1; fi
    if check_port "${NATS_PORT}" || command -v nats-server &> /dev/null; then NATS_UP=1; fi

    if [ "${DB_UP}" -eq 1 ] && [ "${REDIS_UP}" -eq 1 ] && [ "${NATS_UP}" -eq 1 ]; then
        echo "✅ 所有底层服务已成功就绪！"
        break
    fi

    if [ "$i" -eq 30 ]; then
        echo "❌ 超时：部分底层服务未能及时启动就绪。"
        exit 1
    fi
    sleep 1
done

# 初始化数据库与导入 init.sql
echo "📂 正在初始化数据库结构..."
if [ -f "${INIT_SQL}" ]; then
    # 优先使用 Docker 容器内的 psql 执行
    if [ -n "${DOCKER_CMD}" ]; then
        echo "📥 正在通过 Postgres 容器导入 init.sql (等待内部就绪)..."
        SUCCESS=0
        for k in {1..30}; do
            if ${DOCKER_CMD} exec -i goshop-postgres pg_isready -U "${DB_USER}" >/dev/null 2>&1; then
                SUCCESS=1
                break
            fi
            sleep 1
        done
        if [ "${SUCCESS}" -eq 1 ]; then
            ${DOCKER_CMD} exec -i goshop-postgres psql -U "${DB_USER}" -d postgres -c "CREATE DATABASE ${DB_NAME};" >/dev/null 2>&1 || true
            ${DOCKER_CMD} exec -i goshop-postgres psql -U "${DB_USER}" -d "${DB_NAME}" < "${INIT_SQL}" >/dev/null
            echo "✅ 数据库表结构初始化成功！"
        else
            echo "❌ 错误: 容器内 PostgreSQL 虽端口可用，但内部初始化超时。"
            exit 1
        fi
    elif command -v psql &> /dev/null; then
        echo "📥 正在通过本地 psql 导入 init.sql..."
        PGPASSWORD="${DB_PASS}" psql -h 127.0.0.1 -U "${DB_USER}" -d postgres -c "CREATE DATABASE ${DB_NAME};" >/dev/null 2>&1 || true
        PGPASSWORD="${DB_PASS}" psql -h 127.0.0.1 -U "${DB_USER}" -d "${DB_NAME}" -f "${INIT_SQL}" >/dev/null
        echo "✅ 数据库表结构初始化成功！"
    else
        echo "⚠️ 警告: 未找到 psql 命令或运行中的 postgres 容器，跳过自动导入 init.sql。"
        echo "💡 请手动在 Postgres 数据库 ${DB_NAME} 中导入 ${INIT_SQL}。"
    fi
else
    echo "⚠️ 警告: 未找到 ${INIT_SQL} 文件，跳过表结构初始化。"
fi

echo "🎉 GoShop 依赖服务初始化完毕！"
