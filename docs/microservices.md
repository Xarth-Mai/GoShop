# GoShop 微服务说明

当前仓库按单仓库、多进程微服务形态运行。9 个 Go 服务独立进程启动，Caddy 作为唯一公开 HTTP 网关，服务间同步调用为 gRPC-only，异步状态传播走 NATS JetStream。

## 服务端口

| 服务 | HTTP | gRPC | 入口 |
| --- | ---: | ---: | --- |
| user | 8101 | 9101 | `./cmd/goshop-user-service` |
| product | 8102 | 9102 | `./cmd/goshop-product-service` |
| inventory | 8103 | 9103 | `./cmd/goshop-inventory-service` |
| promotion | 8104 | 9104 | `./cmd/goshop-promotion-service` |
| order | 8105 | 9105 | `./cmd/goshop-order-service` |
| payment | 8106 | 9106 | `./cmd/goshop-payment-service` |
| aftersale | 8107 | 9107 | `./cmd/goshop-aftersale-service` |
| cart | 8108 | 9108 | `./cmd/goshop-cart-service` |
| scheduler | 8109 | 9109 | `./cmd/goshop-scheduler-service` |

## 网关

只维护一份 Caddy 配置：

```bash
deploy/Caddyfile.microservices
```

本地 smoke、主机部署和文档都引用这一份配置。公开 HTTP upstream 通过 `GOSHOP_*_HTTP_UPSTREAM` 覆盖：

```bash
GOSHOP_USER_HTTP_UPSTREAM=127.0.0.1:8101
GOSHOP_PRODUCT_HTTP_UPSTREAM=127.0.0.1:8102
GOSHOP_INVENTORY_HTTP_UPSTREAM=127.0.0.1:8103
GOSHOP_PROMOTION_HTTP_UPSTREAM=127.0.0.1:8104
GOSHOP_ORDER_HTTP_UPSTREAM=127.0.0.1:8105
GOSHOP_PAYMENT_HTTP_UPSTREAM=127.0.0.1:8106
GOSHOP_AFTERSALE_HTTP_UPSTREAM=127.0.0.1:8107
GOSHOP_CART_HTTP_UPSTREAM=127.0.0.1:8108
GOSHOP_SCHEDULER_HTTP_UPSTREAM=127.0.0.1:8109
```

这些变量只属于 Caddy 网关，不用于服务间调用。

## 综合实践 2 接口

商品服务承载 POST /api/products/recommendations 与 GET/PUT /api/admin/engine/test-faults；订单服务在结算试算响应中读取同一隔离测试缓存中的故障开关。网关将上述新接口转发至商品服务。配置参见 [综合实践 2 指南](practice2.md)。

## 内部同步调用

服务间同步调用为 gRPC-only：

- gRPC 合约在 `api/proto/*.proto`。
- Go 客户端和服务端代码在 `internal/serviceclient`、`internal/app/runtime.go` 和各服务入口附近。
- 调用方按服务配置 `GOSHOP_*_GRPC_ADDR`，例如 `GOSHOP_ORDER_GRPC_ADDR=127.0.0.1:9105`。
- gRPC metadata 使用 `x-internal-token`，值来自 `server.internal_token`。
- Swagger 只记录公开 HTTP API；内部 gRPC 合约不写入 Swagger。

## 运行配置

每个服务都支持：

```bash
GOSHOP_CONFIG=config.yaml
PORT=8105
GOSHOP_GRPC_PORT=9105
GOSHOP_ORDER_GRPC_ADDR=127.0.0.1:9105
```

端口优先级：

1. `PORT`
2. `GOSHOP_SERVICE_PORT`
3. `GOSHOP_<SERVICE>_PORT`
4. `config.yaml` 中的 `server.port`

gRPC 端口优先级：

1. `GOSHOP_GRPC_PORT`
2. `GOSHOP_<SERVICE>_GRPC_PORT`
3. `config.yaml` 中的 `server.grpc_port`

## 本地运行

```bash
./deploy/build.sh
./deploy/smoke_run.sh start
./deploy/smoke_run.sh check
./deploy/smoke_run.sh stop
```

脚本会启动 NATS、Caddy 和 9 个 GoShop 服务。Caddy 使用 `deploy/Caddyfile.microservices`。

## 事件总线

GoShop 使用 NATS JetStream 做跨库最终一致性。订单、支付、售后等服务在本地事务内写 `outbox_events`，本服务 Outbox publisher 发布到 `goshop.events.<aggregate>.<event>`，消费者用 Inbox 表做幂等处理。

当前事件：

- `goshop.events.order.ordercreated`
- `goshop.events.order.ordercanceled`
- `goshop.events.payment.paymentsucceeded`
- `goshop.events.aftersale.aftersaleapplied`
- `goshop.events.aftersale.aftersalerejected`
- `goshop.events.refund.refundsucceeded`

## 构建与生成

```bash
./deploy/build.sh
GOCACHE=/tmp/goshop-go-build go test ./...
```

Swagger 只面向公开 HTTP API：

```bash
GOCACHE=/tmp/goshop-go-build go run github.com/swaggo/swag/cmd/swag@v1.8.12 init -g cmd/goshop-order-service/main.go -o docs
rm -f docs/docs.go docs/swagger.json
```

Proto 变更后再生成 gRPC 代码：

```bash
./scripts/gen_proto.sh
```

## K8s

`deploy/k8s/` 本轮不处理。本机没有 K8s 环境，真实部署和 dry-run 验证都跳过；不要把 `kubectl` 作为本轮完成条件。
