#!/usr/bin/env bash
set -euo pipefail

# GoShop 微服务本地冒烟调试运行脚本
# 用法:
#   ./deploy/smoke_run.sh start   - 在后台启动所有微服务并重定向日志
#   ./deploy/smoke_run.sh stop    - 停止所有后台运行的微服务
#   ./deploy/smoke_run.sh status  - 查看当前服务的运行状态与日志位置
#   ./deploy/smoke_run.sh check   - 检查 PID、端口、/health、NATS 与致命日志

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
PID_FILE="${PROJECT_ROOT}/bin/.pids"
LOG_DIR="${PROJECT_ROOT}/logs"
CONFIG_FILE="${PROJECT_ROOT}/config.yaml"

SERVICES=()
for d in "${PROJECT_ROOT}"/cmd/goshop-*-service; do
    if [ -d "$d" ]; then
        SERVICES+=("$(basename "$d")")
    fi
done


# 确保 GOCACHE 设置合理，避免在沙箱只读环境下报错
export GOCACHE="/tmp/goshop-go-build"

get_port() {
    case "$1" in
        *user*) echo "8101" ;;
        *product*) echo "8102" ;;
        *inventory*) echo "8103" ;;
        *promotion*) echo "8104" ;;
        *order*) echo "8105" ;;
        *payment*) echo "8106" ;;
        *aftersale*) echo "8107" ;;
        *cart*) echo "8108" ;;
        *scheduler*) echo "8109" ;;
        *) echo "" ;;
    esac
}

start_services() {
    echo "=== 正在启动 GoShop 所有微服务 ==="
    mkdir -p "${LOG_DIR}"

    # 检查并自动构建二进制
    for SERVICE in "${SERVICES[@]}"; do
        if [ ! -f "${PROJECT_ROOT}/bin/${SERVICE}" ]; then
            echo "⚠️ 未找到编译的二进制文件，正在触发一键构建..."
            "${SCRIPT_DIR}/build.sh"
            break
        fi
    done

    if [ -f "${PID_FILE}" ]; then
        echo "❌ 检测到已有 PID 记录文件 ${PID_FILE}，请先执行: ./deploy/smoke_run.sh stop"
        exit 1
    fi

    touch "${PID_FILE}"

    # 优先启动 NATS JetStream 服务
    NATS_BIN=""
    if [ -f "${PROJECT_ROOT}/bin/nats-server" ]; then
        NATS_BIN="${PROJECT_ROOT}/bin/nats-server"
    elif command -v nats-server &> /dev/null; then
        NATS_BIN="nats-server"
    fi

    if [ -n "${NATS_BIN}" ]; then
        echo "🚀 启动 NATS JetStream (端口: 4222) -> 日志: logs/nats-server.log"
        nohup "${NATS_BIN}" -js > "${LOG_DIR}/nats-server.log" 2>&1 &
        PID=$!
        echo "nats-server:${PID}" >> "${PID_FILE}"
        sleep 0.5
    else
        echo "⚠️ 未找到 nats-server 二进制文件，跳过启动 NATS JetStream。"
    fi

    for SERVICE in "${SERVICES[@]}"; do
        PORT=$(get_port "$SERVICE")
        LOG_FILE="${LOG_DIR}/${SERVICE}.log"
        BIN_PATH="${PROJECT_ROOT}/bin/${SERVICE}"

        echo "🚀 启动 ${SERVICE} (端口: ${PORT}) -> 日志: logs/${SERVICE}.log"
        
        # 通过环境变量注入配置和对应端口，使用 nohup 防止终端会话结束导致进程退出
        PORT="${PORT}" GOSHOP_CONFIG="${CONFIG_FILE}" nohup "${BIN_PATH}" > "${LOG_FILE}" 2>&1 &
        PID=$!
        echo "${SERVICE}:${PID}" >> "${PID_FILE}"
        sleep 0.2
    done

    echo "✅ 所有微服务已在后台并发启动！"
    echo "使用 './deploy/smoke_run.sh status' 查看状态，'./deploy/smoke_run.sh stop' 停止服务。"
}

stop_services() {
    echo "=== 正在停止 GoShop 微服务 ==="
    if [ ! -f "${PID_FILE}" ]; then
        echo "⚠️ 未找到 PID 记录文件 ${PID_FILE}，服务可能未启动。"
        return
    fi

    while IFS= read -r line || [ -n "$line" ]; do
        if [ -z "$line" ]; then continue; fi
        SERVICE=$(echo "$line" | cut -d':' -f1)
        PID=$(echo "$line" | cut -d':' -f2)

        if kill -0 "${PID}" 2>/dev/null; then
            echo "⏹️ 正在停止 ${SERVICE} (PID: ${PID})..."
            kill "${PID}"
            
            # 等待最大 3 秒优雅退出，否则强制 kill
            for i in {1..30}; do
                if ! kill -0 "${PID}" 2>/dev/null; then
                    break
                fi
                sleep 0.1
            done
            
            if kill -0 "${PID}" 2>/dev/null; then
                echo "⚠️ 服务未响应，强制杀死进程 (PID: ${PID})..."
                kill -9 "${PID}"
            fi
        else
            echo "ℹ️ 服务 ${SERVICE} (PID: ${PID}) 已经退出。"
        fi
    done < "${PID_FILE}"

    rm -f "${PID_FILE}"
    echo "✅ 所有微服务进程已清理完成！"
}

show_status() {
    echo "=== GoShop 微服务运行状态 ==="
    if [ ! -f "${PID_FILE}" ]; then
        echo "❌ 服务未在后台运行（无 PID 记录）。"
        return
    fi

    printf "%-30s %-10s %-10s\n" "服务名称" "PID" "运行状态"
    printf "%-30s %-10s %-10s\n" "------------------------------" "----------" "----------"
    while IFS= read -r line || [ -n "$line" ]; do
        if [ -z "$line" ]; then continue; fi
        SERVICE=$(echo "$line" | cut -d':' -f1)
        PID=$(echo "$line" | cut -d':' -f2)

        if kill -0 "${PID}" 2>/dev/null; then
            STATUS="RUNNING"
        else
            STATUS="STOPPED"
        fi
        printf "%-30s %-10s %-10s\n" "${SERVICE}" "${PID}" "${STATUS}"
    done < "${PID_FILE}"
}

check_tcp() {
    local HOST="$1"
    local PORT="$2"

    if command -v nc >/dev/null 2>&1; then
        nc -z "${HOST}" "${PORT}" >/dev/null 2>&1
    else
        (echo > "/dev/tcp/${HOST}/${PORT}") >/dev/null 2>&1
    fi
}

check_health() {
    local PORT="$1"

    if ! command -v curl >/dev/null 2>&1; then
        echo "SKIP curl 未安装，跳过 /health"
        return 0
    fi

    curl -fsS --max-time 2 "http://127.0.0.1:${PORT}/health" >/dev/null
}

check_services() {
    echo "=== GoShop 微服务 smoke check ==="
    local FAIL=0

    if [ ! -f "${PID_FILE}" ]; then
        echo "FAIL 未找到 PID 记录文件 ${PID_FILE}"
        exit 1
    fi

    while IFS= read -r line || [ -n "$line" ]; do
        if [ -z "$line" ]; then continue; fi
        SERVICE=$(echo "$line" | cut -d':' -f1)
        PID=$(echo "$line" | cut -d':' -f2)
        PORT=$(get_port "${SERVICE}")

        if kill -0 "${PID}" 2>/dev/null; then
            echo "OK   ${SERVICE} PID ${PID}"
        else
            echo "FAIL ${SERVICE} PID ${PID} 不存在"
            FAIL=1
        fi

        if [ "${SERVICE}" = "nats-server" ]; then
            if check_tcp 127.0.0.1 4222; then
                echo "OK   nats-server 端口 4222"
            else
                echo "FAIL nats-server 端口 4222 未连通"
                FAIL=1
            fi
            continue
        fi

        if [ -n "${PORT}" ]; then
            if check_tcp 127.0.0.1 "${PORT}"; then
                echo "OK   ${SERVICE} 端口 ${PORT}"
            else
                echo "FAIL ${SERVICE} 端口 ${PORT} 未连通"
                FAIL=1
            fi

            if check_health "${PORT}"; then
                echo "OK   ${SERVICE} /health"
            else
                echo "FAIL ${SERVICE} /health"
                FAIL=1
            fi
        fi
    done < "${PID_FILE}"

    if [ -d "${LOG_DIR}" ] && grep -Eisn "panic|fatal|segmentation fault|address already in use|connection refused|no such file|permission denied" "${LOG_DIR}"/*.log >/tmp/goshop-smoke-log-hits 2>/dev/null; then
        echo "FAIL 日志发现常见致命关键字:"
        cat /tmp/goshop-smoke-log-hits
        FAIL=1
    else
        echo "OK   日志未发现常见致命关键字"
    fi

    return "${FAIL}"
}

COMMAND="${1:-}"
case "${COMMAND}" in
    start)
        start_services
        ;;
    stop)
        stop_services
        ;;
    status)
        show_status
        ;;
    check)
        check_services
        ;;
    *)
        echo "用法: $0 {start|stop|status|check}"
        exit 1
        ;;
esac
