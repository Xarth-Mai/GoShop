# GoShop Microservice Split

This repository now supports two deployment shapes:

1. `go run ./cmd/goshop-*-service`: single-repository, multi-process services routed by Caddy.

The split has evolved from a transitional shared-DB split to a **fully decoupled physical microservice split**. Each service now connects to its own independent database schema and runs local database migrations on startup. Cross-service business calls are gRPC-first, with the existing point-to-point HTTP-RPC `/api/internal/*` surface kept only as rollback/compatibility fallback and local unit-test support. Asynchronous communication uses a NATS JetStream message bus with idempotent Inbox consumer reconciliation.

## Services

| Service | Default HTTP port | Default gRPC port | Entrypoint | Exact API Routes (Registered in Code) |
| --- | ---: | ---: | --- | --- |
| user | 8101 | 9101 | `./cmd/goshop-user-service` | `/api/auth/*` (auth/sign-key, login, register, refresh), `/api/addresses*` |
| product | 8102 | 9102 | `./cmd/goshop-product-service` | `/api/categories`, `/api/products*` |
| inventory | 8103 | 9103 | `./cmd/goshop-inventory-service` | `/api/seckill` (High-concurrency memory stock pre-deduct) |
| promotion | 8104 | 9104 | `./cmd/goshop-promotion-service` | `/api/coupons`, `/api/user-coupons*` |
| order | 8105 | 9105 | `./cmd/goshop-order-service` | `/api/checkout/*`, `/api/orders*`, `/api/seckill` (Fallback route, not proxied here by gateway) |
| payment | 8106 | 9106 | `./cmd/goshop-payment-service` | `/api/payments/callback/mock`, `/api/payments`, `/api/payments/:id`, `/api/pay` |
| aftersale | 8107 | 9107 | `./cmd/goshop-aftersale-service` | `/api/orders/:id/refund` (Apply), `/api/admin/orders/:id/refund/audit` (Admin audit) |
| cart | 8108 | 9108 | `./cmd/goshop-cart-service` | `/api/cart*` |
| scheduler | 8109 | 9109 | `./cmd/goshop-scheduler-service` | `/health`, `/metrics` (Runs delay queue worker and scheduled maintenance) |

Each service supports configuration overrides via environment variables.

### Microservice Routing & Gateway Rules

1. **SecKill Traffic Routing**:
   - Both `goshop-inventory-service` (port `8103`) and `goshop-order-service` (port `8105`) register the `POST /api/seckill` handler in code.
   - In the multi-process microservice runtime, Caddy gateway (see `deploy/Caddyfile.microservices`) directs all `/api/seckill` traffic exclusively to the `inventory` service on port `8103`. The `order` service on port `8105` only handles normal checkout, listings, and detail lookups.

2. **AfterSale Refund Routing Clarification**:
   - The Gin code registers `/api/orders/:id/refund` for users to apply for refunds, and `/api/admin/orders/:id/refund/audit` under the admin route group for auditing.
   - Note that `deploy/Caddyfile.microservices` includes a rule matching `/api/orders/*/refund/audit`. This is redundant as the actual Go backend registers the audit handler at the `/api/admin/...` prefix. All valid audit requests route to port `8107` via `/api/admin/orders/*/refund/audit`.

3. **Background Worker Ownership**:
   - `goshop-order-service`, `goshop-payment-service`, and `goshop-aftersale-service` start local Outbox publishers for events written by their own transactions.
   - The `goshop-scheduler-service` (port `8109`) owns scheduled work such as the Reliable Delay Queue Worker (`StartReliableDelayQueueWorker`), which claims timeout jobs from Valkey and calls the order service over `/api/internal/orders/:id/cancel-pending`.

4. **gRPC Runtime**:
   - Service binaries now start HTTP and gRPC in the same process and shut both down on `SIGINT`/`SIGTERM`.
   - gRPC registers generated internal services plus real read handlers for address snapshot, product detail/cart-summary/review lookup, order payment/refund/review eligibility source, payment by-order, aftersale by-order/reporting reads, and inventory reservations/SKU stock; migrated writes include stock reserve/release/restock, coupon lock/release, cart clear, and order cancel/seckill/refund state transitions.
   - Business clients use gRPC first for migrated reads and writes, then fall back to the existing HTTP-RPC path; `/api/internal/*` remains the rollback and compatibility surface.
   - Unary gRPC calls require metadata `x-internal-token` matching `server.internal_token`; health checks are left open for probes.

### Port and Configuration Overrides

Each microservice supports configuration and port adjustments via environment variables (resolved in `internal/app/runtime.go`):

1. **Configuration File**: Specify the config path using `GOSHOP_CONFIG`. Defaults to `config.yaml` in the working directory.
2. **Port Binding Precedence**:
   - First Priority: `PORT` environment variable (e.g. `PORT=9000`).
   - Second Priority: `GOSHOP_SERVICE_PORT` environment variable.
   - Third Priority: Service-specific port environment variables, which default to:
     - `GOSHOP_USER_PORT` (for `user` service, default `8101`)
     - `GOSHOP_PRODUCT_PORT` (for `product` service, default `8102`)
     - `GOSHOP_INVENTORY_PORT` (for `inventory` service, default `8103`)
     - `GOSHOP_PROMOTION_PORT` (for `promotion` service, default `8104`)
     - `GOSHOP_ORDER_PORT` (for `order` service, default `8105`)
     - `GOSHOP_PAYMENT_PORT` (for `payment` service, default `8106`)
     - `GOSHOP_AFTERSALE_PORT` (for `aftersale` service, default `8107`)
     - `GOSHOP_CART_PORT` (for `cart` service, default `8108`)
     - `GOSHOP_SCHEDULER_PORT` (for `scheduler` service, default `8109`)
   - Fourth Priority: If none of the above are set, it falls back to the port specified in `config.yaml` (e.g., `server.port` which is `3233`).

3. **gRPC Port Binding**:
   - First Priority: `GOSHOP_GRPC_PORT` environment variable overrides the gRPC port for the process. `GOSHOP_GRPC_PORT=0` disables gRPC for that process.
   - Second Priority: Service-specific gRPC port variables, which default to:
     - `GOSHOP_USER_GRPC_PORT` (default `9101`)
     - `GOSHOP_PRODUCT_GRPC_PORT` (default `9102`)
     - `GOSHOP_INVENTORY_GRPC_PORT` (default `9103`)
     - `GOSHOP_PROMOTION_GRPC_PORT` (default `9104`)
     - `GOSHOP_ORDER_GRPC_PORT` (default `9105`)
     - `GOSHOP_PAYMENT_GRPC_PORT` (default `9106`)
     - `GOSHOP_AFTERSALE_GRPC_PORT` (default `9107`)
     - `GOSHOP_CART_GRPC_PORT` (default `9108`)
     - `GOSHOP_SCHEDULER_GRPC_PORT` (default `9109`)
   - Third Priority: if a caller uses the shared runtime without a service default, `server.grpc_port` is used.
   - If no gRPC port is configured and no service default is provided, gRPC is disabled and HTTP still starts normally.

4. **gRPC Client Fallback And Rollback**:
   - Set `GOSHOP_FORCE_INTERNAL_FALLBACK=1` only in tests or a temporary rollback window to force migrated clients back to HTTP-RPC plus local fallback.
   - Override a migrated target with `GOSHOP_USER_GRPC_ADDR`, `GOSHOP_PRODUCT_GRPC_ADDR`, `GOSHOP_INVENTORY_GRPC_ADDR`, `GOSHOP_PROMOTION_GRPC_ADDR`, `GOSHOP_ORDER_GRPC_ADDR`, `GOSHOP_PAYMENT_GRPC_ADDR`, `GOSHOP_AFTERSALE_GRPC_ADDR`, or `GOSHOP_CART_GRPC_ADDR`.
   - In Kubernetes, set those variables to Service DNS names such as `goshop-inventory-service:9103`; locally they default to `127.0.0.1:9101-9108`.
   - Do not default-disable HTTP fallback until real Docker/Kubernetes gRPC health and business-flow validation has passed. The operator who enables the force-fallback switch owns removing it after the incident/test.

5. **Kubernetes Configuration Overrides**:
   - `deploy/k8s/` keeps `config.yaml` non-sensitive and injects sensitive/runtime values through explicit environment variables.
   - Supported runtime overrides include `GOSHOP_INTERNAL_TOKEN`, `GOSHOP_JWT_SECRET`, `GOSHOP_POSTGRES_HOST`, `GOSHOP_POSTGRES_PORT`, `GOSHOP_POSTGRES_USER`, `GOSHOP_DB_PASSWORD`, `GOSHOP_DB_NAME_PREFIX`, `GOSHOP_REDIS_ADDR`, `GOSHOP_REDIS_PASSWORD`, and `GOSHOP_NATS_URL`.
   - If a service needs a fully custom database DSN, set `GOSHOP_<SERVICE>_DB_DSN`, for example `GOSHOP_PAYMENT_DB_DSN`.
   - Remaining HTTP-RPC calls use `GOSHOP_<SERVICE>_HTTP_ADDR` in Kubernetes, for example `GOSHOP_PROMOTION_HTTP_ADDR=goshop-promotion-service:8104`. Local defaults remain `127.0.0.1:8101-8109`.

## Local Run

```bash
GOSHOP_CONFIG=config.yaml go run ./cmd/goshop-user-service
GOSHOP_CONFIG=config.yaml go run ./cmd/goshop-product-service
GOSHOP_CONFIG=config.yaml go run ./cmd/goshop-order-service
GOSHOP_CONFIG=config.yaml go run ./cmd/goshop-payment-service
GOSHOP_CONFIG=config.yaml go run ./cmd/goshop-aftersale-service
GOSHOP_CONFIG=config.yaml go run ./cmd/goshop-cart-service
GOSHOP_CONFIG=config.yaml go run ./cmd/goshop-promotion-service
GOSHOP_CONFIG=config.yaml go run ./cmd/goshop-inventory-service
GOSHOP_CONFIG=config.yaml go run ./cmd/goshop-scheduler-service
```

Use `deploy/Caddyfile.microservices` to route the current frontend API paths to these ports without changing the Vue app.
The microservice Caddy gateway listens on `:8080`. Its own probe is `/gateway-health`; `/health` and `/metrics` are proxied to `goshop-scheduler-service` on `:8109`.

Each Go service keeps `/health` response compatibility for existing smoke checks and also exposes `/ready` for traffic readiness. `/ready` returns `503` when required startup dependencies are unavailable: database, Redis/Valkey, or NATS.

For Cloudflare Tunnel deployment, see `docs/deployment.md` and `deploy/cloudflared/config.yml`.

## Event Bus (NATS JetStream)

GoShop uses **NATS JetStream** as its enterprise-level event message bus.
Transactional business events are written to `outbox_events` in the same database transaction as the state change. The owning service's local Outbox publisher polls pending events and publishes them to NATS JetStream under the subject pattern: `goshop.events.<aggregate>.<event>`.

Upon successful publication and NATS ACK, the local publisher marks the outbox event as sent. Idempotent consumers subscribe to these subjects via Queue Groups (e.g. `goshop-order-service-group`) and process incoming events wrapped in transactional Inbox tables (`inbox_events`) to prevent double-spending and ensure eventual consistency.

Current NATS JetStream events:

- `goshop.events.order.ordercreated`
- `goshop.events.order.ordercanceled`
- `goshop.events.payment.paymentsucceeded`
- `goshop.events.aftersale.aftersaleapplied`
- `goshop.events.aftersale.aftersalerejected`
- `goshop.events.refund.refundsucceeded`

---

## Internal Synchronous Compatibility Contracts

To ensure absolute database isolation, services now communicate synchronously through generated gRPC internal services first. The `/api/internal/*` HTTP-RPC path remains a private compatibility and rollback surface, not the public API.
All internal requests require a secure verification header:

- `X-Internal-Token`: `goshop_internal_communication_secret_token`

The Go implementation also contains local SQLite/GORM fallback handlers in `core.CallInternalService` so monolith mode and unit tests can run without launching all service processes.
HTTP-RPC failures now include `method`, `path`, `targetPort`, and HTTP `status` where available; network failures still trigger the existing local fallback path without changing fallback conditions.
Swagger (`docs/swagger.yaml`) documents only external HTTP API paths. Internal gRPC contracts live in `api/proto/*.proto`, and `/api/internal/*` must stay out of the gateway/public API surface.

### HTTP-RPC Contract Matrix

This matrix is the source of truth for the current HTTP-RPC fallback surface after gRPC-first migration. `caller service` excludes `core/*_test.go` fallback/client tests; those test paths are covered by the same contract rows.

| Method | Path | Owner service | Caller service | Type | Auto retry | Local fallback | Original docs status | gRPC priority |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| GET | `/api/internal/addresses/:id/snapshot?userId=:userId` | user | checkout, order | read | allowed | yes | existing | P0 |
| GET | `/api/internal/products/:id` | product | checkout, order, inventory, admin order | read | allowed | yes | existing | P0 |
| GET | `/api/internal/products/:id/cart-summary` | product | cart, order dashboard | read | allowed | yes | response updated | P1 |
| GET | `/api/internal/reviews/by-order/:orderId?userId=:userId` | product | order | read | allowed | no | gRPC-first, HTTP fallback | P2 |
| POST | `/api/internal/inventory/reserve` | inventory | order | idempotent write by `orderId + skuId` | explicit idempotency key only | yes | existing | P0 |
| POST | `/api/internal/inventory/release` | inventory | order | idempotent write | allowed | yes | existing | P0 |
| POST | `/api/internal/inventory/restock` | inventory | aftersale | idempotent write by `refundId/afterSaleId + skuId` | explicit idempotency key only | yes | gRPC-first, HTTP fallback | P0 |
| GET | `/api/internal/inventory/reservations/:orderId` | inventory | order | read | allowed | yes | existing | P1 |
| GET | `/api/internal/inventory/skus/:skuId` | inventory | product | read | allowed | no | gRPC-first, HTTP fallback | P1 |
| POST | `/api/internal/promotion/candidates` | promotion | checkout | read | allowed | yes | gRPC-first, HTTP fallback | P0 |
| POST | `/api/internal/promotion/lock` | promotion | order | idempotent write by `orderId` | explicit idempotency key only | yes | existing | P0 |
| POST | `/api/internal/promotion/release` | promotion | order | idempotent write | allowed | yes | existing | P0 |
| POST | `/api/internal/orders/seckill-create` | order | inventory, order fallback route | idempotent write by `orderId` | explicit idempotency key only | yes | existing | P0 |
| GET | `/api/internal/orders/:id/payment-source?userId=:userId` | order | payment | read | allowed | yes | existing | P0 |
| GET | `/api/internal/orders/:id/refund-source?userId=:userId` | order | aftersale | read | allowed | yes | existing | P0 |
| GET | `/api/internal/orders/:id/review-eligibility?userId=:userId&skuId=:skuId` | order | product | read | allowed | yes | gRPC-first, HTTP fallback | P1 |
| POST | `/api/internal/orders/:id/cancel-pending` | order | scheduler | idempotent write | allowed | yes | existing | P0 |
| GET | `/api/internal/orders/expired-pending?limit=:limit` | order | scheduler | read | allowed | yes | existing | P0 |
| POST | `/api/internal/orders/:id/refund-apply` | order | aftersale | idempotent write by current Applying `orderId + userId` | explicit idempotency key only | yes | gRPC-first, HTTP fallback | P0 |
| POST | `/api/internal/orders/:id/refund-complete` | order | aftersale | idempotent write by order refund state | allowed | yes | existing | P0 |
| POST | `/api/internal/orders/:id/refund-reject` | order | aftersale | idempotent write | allowed | yes | existing | P0 |
| POST | `/api/internal/orders/:id/ship` | order | none found | non-idempotent write | forbidden | no | added | P1 |
| GET | `/api/internal/payments/by-order/:orderId` | payment | order, admin order | read | allowed | yes | existing | P1 |
| GET | `/api/internal/aftersales/by-order/:orderId` | aftersale | order, admin order | read | allowed | yes | existing | P1 |
| GET | `/api/internal/aftersales/pending-count` | aftersale | order dashboard | read | allowed | yes | gRPC-first, HTTP fallback | P2 |
| GET | `/api/internal/aftersales/all-refunds` | aftersale | payment | read | allowed | yes | gRPC-first, HTTP fallback | P2 |
| POST | `/api/internal/cart/clear-items` | cart | order | idempotent write | allowed | yes | existing | P1 |

Priority meaning: P0 = transactional checkout/payment/refund/scheduler path; P1 = user/admin aggregation or operational command; P2 = dashboard/reporting/optional enrichment.

### 1. User Service (:8101)

#### GET `/api/internal/addresses/:id/snapshot?userId=:userId`

- **Description**: Fetch an address snapshot for checkout/order creation.
- **Response**:

  ```json
  {
    "id": 1,
    "userId": 1,
    "receiverName": "张小华",
    "receiverPhone": "13800138000",
    "province": "北京市",
    "city": "北京市",
    "district": "朝阳区",
    "detailAddress": "科创大厦 10 层 1001 室",
    "fullAddress": "北京市北京市朝阳区科创大厦 10 层 1001 室"
  }
  ```

### 2. Product Service (:8102)

#### GET `/api/internal/products/:id`

- **Description**: Fetch Sku detail information by Sku ID.
- **Response**: Sku JSON object.

#### GET `/api/internal/products/:id/cart-summary`

- **Description**: Fetch the product summary used by cart and order list displays.
- **Response**: `{ "skuId": 1, "spuId": 1, "spuName": "...", "skuName": "...", "categoryName": "...", "price": 39900, "image": "..." }`

#### GET `/api/internal/reviews/by-order/:orderId?userId=:userId`

- **Description**: Fetch product reviews already submitted for an order, optionally scoped to a user.
- **gRPC**: `ProductInternalService.ListReviewsByOrder` is the primary order-detail client path; HTTP-RPC remains the fallback.
- **Response**: Array of `ProductReview` objects.

### 3. Inventory Service (:8103)

#### POST `/api/internal/inventory/reserve`

- **Description**: Lock/reserve stock for an order.
- **Payload**:

  ```json
  {
    "orderId": "GS-1700000-01",
    "userId": 1,
    "items": [
      { "skuId": 1, "qty": 2 }
    ]
  }
  ```

- **Response**: `{ "status": "success" }`

#### POST `/api/internal/inventory/release`

- **Description**: Release/unlock reserved stock for canceled orders.
- **Payload**: `{ "orderId": "GS-1700000-01" }`
- **Response**: `{ "status": "success" }`

#### POST `/api/internal/inventory/restock`

- **Description**: Restock sold inventory by SKU/quantity after approved aftersale. Inventory owns the persistent dedupe credential and only applies the first request for each `refundId/afterSaleId + skuId`.
- **gRPC**: `InventoryInternalService.RestockStock` is the primary aftersale approval path; HTTP-RPC remains the fallback when gRPC is unavailable, deadline exceeded, or unimplemented.
- **Payload**: `{ "orderId": "GS-1700000-01", "refundId": "RF-1700000-01", "afterSaleId": "AS-GS-1700000-01-123", "items": [{ "skuId": 1, "quantity": 1 }] }`
- **Response**: `{ "status": "success" }`

#### GET `/api/internal/inventory/reservations/:orderId`

- **Description**: Fetch reservation rows for order detail aggregation.
- **Response**: Array of `InventoryReservation`.

#### GET `/api/internal/inventory/skus/:skuId`

- **Description**: Fetch available inventory for a SKU for product detail display.
- **gRPC**: `InventoryInternalService.GetSkuInventory` is the primary product-detail client path; HTTP-RPC remains the fallback.
- **Response**: `{ "available": 10 }`

### 4. Promotion/Coupon Service (:8104)

#### POST `/api/internal/promotion/candidates`

- **Description**: Fetch all eligible coupons and calculate potential discounts for a shopping cart.
- **gRPC**: `PromotionInternalService.ListCouponCandidates` is the primary checkout client path; HTTP-RPC remains the fallback for unavailable, deadline, unimplemented, or read failures.
- **Payload**:

  ```json
  {
    "userId": 1,
    "selectedUserCouponId": 0,
    "subtotal": 45000
  }
  ```

- **Response**: Array of eligible CouponCandidate objects.

#### POST `/api/internal/promotion/lock`

- **Description**: Lock a user coupon to prevent double-spending during order checkout.
- **Payload**:

  ```json
  {
    "userId": 1,
    "userCouponId": 1,
    "orderId": "GS-1700000-01",
    "subtotal": 45000
  }
  ```

- **Response**: `{ "discountAmount": 1000 }`

#### POST `/api/internal/promotion/release`

- **Description**: Release a locked user coupon for canceled orders.
- **Payload**:

  ```json
  {
    "userCouponId": 1,
    "orderId": "GS-1700000-01"
  }
  ```

- **Response**: `{ "status": "success" }`

### 5. Order Service (:8105)

#### POST `/api/internal/orders/seckill-create`

- **Description**: Create the order record for a seckill request after inventory service succeeds in Valkey pre-deduct.
- **Payload**:

  ```json
  {
    "orderId": "SK-1700000-01",
    "userId": 1,
    "skuId": 1,
    "price": 39900,
    "quantity": 1,
    "payExpireAt": "2026-07-01T12:00:15Z"
  }
  ```

#### GET `/api/internal/orders/:id/payment-source?userId=:userId`

- **Description**: Fetch order amount/status data needed by payment service to create or settle payment orders.

#### GET `/api/internal/orders/:id/refund-source?userId=:userId`

- **Description**: Fetch order/item refundable amount and quantity data used by aftersale service.

#### POST `/api/internal/orders/:id/cancel-pending`

- **Description**: Idempotently cancel a pending payment order and release inventory/coupon through downstream services.
- **Payload**: `{ "reason": "支付超时自动取消并释放库存" }`
- **Response**: `{ "orderId": "GS-...", "status": 60, "canceled": true }`

#### GET `/api/internal/orders/expired-pending?limit=100`

- **Description**: Return expired pending order IDs for scheduler DB fallback scans.

#### POST `/api/internal/orders/:id/refund-apply`

- **Description**: Mark an order as refund-applying after aftersale service accepts an application. A duplicate current Applying request for the same `orderId + userId` is a stable success and does not append another state log.
- **gRPC**: `OrderInternalService.ApplyRefund` is the primary aftersale application path; HTTP-RPC remains the fallback when gRPC is unavailable, deadline exceeded, or unimplemented.
- **Payload**: `{ "userId": 1, "reason": "不想要了", "proof": "https://..." }`
- **Response**: `{ "status": "success" }`

#### POST `/api/internal/orders/:id/refund-complete`

- **Description**: Update refunded amounts and final order pay/refund status after aftersale approval.
- **Payload**: `{ "items": [{ "orderItemId": 1, "amount": 1000 }], "remark": "审核通过" }`
- **Response**: `{ "status": "success" }`

#### POST `/api/internal/orders/:id/refund-reject`

- **Description**: Mark an order refund request as rejected.
- **Response**: `{ "status": "success" }`

#### GET `/api/internal/orders/:id/review-eligibility?userId=:userId&skuId=:skuId`

- **Description**: Check if user has eligibility to review SKU in completed order.
- **gRPC**: `OrderInternalService.GetReviewEligibility` is the primary review-submit client path; HTTP-RPC remains the fallback.
- **Response**: `{ "eligible": true }`

#### POST `/api/internal/orders/:id/ship`

- **Description**: Mark a paid order as shipped from an internal caller.
- **Payload**: `{ "trackingNo": "SF123", "carrier": "SF Express" }`
- **Response**: `{ "status": "success" }`

### 6. Payment Service (:8106)

#### GET `/api/internal/payments/by-order/:orderId`

- **Description**: Fetch latest payment order for order detail aggregation.
- **Response**: `PaymentOrder` JSON object, or 404 if not created.

### 7. AfterSale Service (:8107)

#### GET `/api/internal/aftersales/by-order/:orderId`

- **Description**: Fetch aftersale orders and refund orders for order detail aggregation.
- **Response**:

  ```json
  {
    "afterSales": [],
    "refundOrders": []
  }
  ```

#### GET `/api/internal/aftersales/all-refunds`

- **Description**: Fetch all refund orders for reconciliation/reconciliation reports.
- **gRPC**: `AfterSaleInternalService.ListAllRefunds` is the primary admin finance client path; HTTP-RPC remains the fallback.
- **Response**: Array of `RefundOrder` objects.

#### GET `/api/internal/aftersales/pending-count`

- **Description**: Fetch pending aftersale application count for admin dashboard aggregation.
- **gRPC**: `AfterSaleInternalService.GetPendingAfterSaleCount` is the primary admin dashboard client path; HTTP-RPC remains the fallback.
- **Response**: `{ "count": 1 }`

### 8. Cart Service (:8108)

#### POST `/api/internal/cart/clear-items`

- **Description**: Remove purchased SKU rows from the user's cart after order creation.
- **Payload**: `{ "userId": 1, "skuIds": [1, 2] }`
- **Response**: `{ "status": "success" }`

## gRPC Service Boundary Recommendations

- `user.proto`: address snapshot read is migrated to gRPC client with HTTP fallback.
- `product.proto`: SKU detail, cart-summary, and review lookup reads are migrated to gRPC client with HTTP fallback.
- `inventory.proto`: reservation and SKU-stock reads plus reserve/release/restock writes are migrated to gRPC client with HTTP fallback. Restock keeps `refundId/afterSaleId + skuId` as the idempotency boundary.
- `promotion.proto`: candidates read plus lock/release writes are migrated to gRPC client with HTTP fallback. Keep `orderId` on lock/release as the retry boundary.
- `order.proto`: payment-source/refund-source/review-eligibility/expired-pending reads and cancel-pending/refund-apply/refund-complete/refund-reject/seckill-create writes are migrated to gRPC client with HTTP fallback. Refund-apply is stable for duplicate current Applying requests.
- `payment.proto`: by-order read is migrated to gRPC client with HTTP fallback.
- `aftersale.proto`: by-order and reporting reads are migrated to gRPC client with HTTP fallback.
- `cart.proto`: clear-items write is migrated to gRPC client with HTTP fallback; it remains best-effort in the caller.

### Write gRPC Migration Strategy

| Internal write | Client path | gRPC fallback | Retry policy |
| --- | --- | --- | --- |
| `POST /api/internal/orders/:id/cancel-pending` | scheduler -> order gRPC | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry in client; scheduler keeps its existing delayed retry |
| `POST /api/internal/promotion/release` | `OrderCanceled` event -> promotion consumer; gRPC kept for compatibility | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; Inbox + coupon lock state guard idempotency |
| `POST /api/internal/inventory/release` | `OrderCanceled` event -> inventory consumer; gRPC kept for compatibility | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; Inbox + reservation status guard idempotency |
| `POST /api/internal/cart/clear-items` | order -> cart gRPC | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; caller remains best-effort |
| `POST /api/internal/promotion/lock` | order -> promotion gRPC | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; `orderId` is the idempotency boundary |
| `POST /api/internal/inventory/reserve` | order -> inventory gRPC | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; `orderId + skuId` is the idempotency boundary |
| `POST /api/internal/orders/:id/refund-complete` | `RefundSucceeded` event -> order consumer; gRPC kept for compatibility | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; Inbox + order refund state guard idempotency |
| `POST /api/internal/orders/:id/refund-reject` | `AfterSaleRejected` event -> order consumer; gRPC kept for compatibility | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; rejected state is stable no-op |
| `POST /api/internal/orders/seckill-create` | seckill handler -> order gRPC | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; `orderId` is the idempotency boundary |
| `POST /api/internal/inventory/restock` | `RefundSucceeded` event -> inventory consumer; gRPC kept for compatibility | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; `refundId/afterSaleId + skuId` is the idempotency boundary |
| `POST /api/internal/orders/:id/refund-apply` | `AfterSaleApplied` event -> order consumer; gRPC kept for compatibility | HTTP only when gRPC is unavailable, deadline exceeded, or unimplemented | no automatic retry; current Applying `orderId + userId` is the idempotency boundary |

Current write ownership rule: order creation may synchronously reserve stock and lock coupons before the local order commit, with compensating release on local commit failure. Cancellation and aftersale state propagation are asynchronous: order and aftersale publish Outbox events, and inventory/promotion/order consumers apply final state through Inbox-protected local transactions.

## Database Bootstrap And Seed Data

Schema comes from service-owned Go models via AutoMigrate. Seed data is imported explicitly with `deploy/seed.sh` after services have started:

- `goshop-user-service`: `users`, `addresses`, `test_user` with password `123456`
- `goshop-product-service`: categories, SPUs, SKUs
- `goshop-inventory-service`: SKU inventory rows derived from catalog seed data
- `goshop-promotion-service`: coupons and demo user coupons

Use the unified entrypoint:

```bash
./deploy/bootstrap.sh --seed
./deploy/bootstrap.sh --reset --yes --seed
```

Swagger is generated from handler annotations with:

```bash
GOCACHE=/tmp/goshop-go-build go run github.com/swaggo/swag/cmd/swag@v1.8.12 init -g cmd/goshop-order-service/main.go -o docs && rm docs/docs.go docs/swagger.json
```

## Proto Generation

Install local protoc tools:

```bash
sudo apt-get install -y protobuf-compiler
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
```

Generate Go and gRPC code:

```bash
./scripts/gen_proto.sh
git diff --exit-code api/gen
```

---

## Build

```bash
# Compile all 9 microservices to bin/
./deploy/build.sh
```
