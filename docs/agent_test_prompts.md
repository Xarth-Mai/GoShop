# Agent Test Prompts

The core implementation work is kept in this repository. The following prompts are intended for follow-up agents to expand non-core verification without changing the service contracts unless a real bug is found.

## Prompt 1: Microservice Smoke Flow

You are working in `/home/lzzz/MyProjects/GoShop`. Do not redesign the architecture. Verify the current physical split runtime with NATS JetStream and per-service databases.

Tasks:

1. Run `GOCACHE=/tmp/goshop-go-build go test ./...` and `bun run build` inside `web`.
2. Use `./deploy/build.sh` to build all service binaries.
3. Use `./deploy/smoke_run.sh start` to start NATS and all GoShop services, then run `./deploy/smoke_run.sh status` and `./deploy/smoke_run.sh check`.
4. Through Caddy or direct service ports, manually verify: login as `test_user` with password `123456`, list products, add cart, checkout preview, create order, create payment, mock pay, view order detail.
5. Stop services with `./deploy/smoke_run.sh stop`.

Deliverable:

- A concise report with command outputs, failing logs if any, and exact file/line references for confirmed bugs only.

## Prompt 2: Frontend E2E Coverage

You are working in `/home/lzzz/MyProjects/GoShop`. Add Playwright or the repository's existing frontend test style for user-facing flows. Keep backend business logic unchanged unless the tests reveal a confirmed defect.

Flows to cover:

1. Register a user through `/register`, then log in.
2. Log in as `test_user` / `123456`.
3. Product detail -> cart -> checkout preview -> order creation.
4. Order detail payment panel: create payment, call mock pay, show payment/order status.
5. Refund request from order detail/list if UI support exists; otherwise document the missing UI and verify API manually.

Deliverable:

- Test files and a short report explaining how to run them.
- If browser automation needs seed data or service startup changes, document the minimal setup rather than embedding sleeps or brittle assumptions.

## Prompt 3: Contract And Failure-Mode Tests

You are working in `/home/lzzz/MyProjects/GoShop`. Expand Go tests around the internal HTTP-RPC contracts and failure behavior. Do not remove local fallback support in `core.CallInternalService`.

Coverage targets:

1. User address snapshot fallback and missing address behavior.
2. Cart clear-items fallback idempotency.
3. Order payment-source, refund-source, seckill-create, cancel-pending, expired-pending fallback behavior.
4. Payment service should create/settle payment rows without requiring local `orders` table.
5. AfterSale service should apply/approve/reject without requiring local `orders` or `inventory` tables, using internal RPC fallback in shared test DB.
6. Inventory reservation/restock should reject negative transitions and preserve non-negative available/reserved/sold.

Deliverable:

- Focused Go tests with clear package ownership.
- Keep `GOCACHE=/tmp/goshop-go-build go test ./...` green.

## Prompt 4: Swagger And Documentation QA

You are working in `/home/lzzz/MyProjects/GoShop`. Validate that public API docs remain accurate after microservice split.

Tasks:

1. Regenerate Swagger with `GOCACHE=/tmp/goshop-go-build go run github.com/swaggo/swag/cmd/swag@v1.8.12 init -g cmd/goshop-order-service/main.go -o docs && rm docs/docs.go docs/swagger.json`.
2. Confirm `docs/swagger.yaml` contains all public routes and no `/api/internal/*` routes.
3. Compare `docs/microservices.md`, `README.md`, and `deploy/Caddyfile.microservices` for route drift.
4. Check that docs do not refer to Redis Stream as the current event bus; current event bus is NATS JetStream.

Deliverable:

- A short doc QA report and patches for confirmed drift only.

## Prompt 5: gRPC And Kubernetes Verification

You are working in `/home/lzzz/MyProjects/GoShop`. Verify the gRPC + K8s baseline without changing business behavior.

Tasks:

1. Run `GOCACHE=/tmp/goshop-go-build go test ./...`, `GOCACHE=/tmp/goshop-go-build go build ./...`, `cd web && bun run build`, and `./deploy/build.sh`.
2. If Docker is available, run `docker build -t goshop:test .`.
3. If kubectl is available, run `kubectl apply --dry-run=client -f deploy/k8s`.
4. In a real K8s environment, apply `deploy/k8s` to an empty namespace, port-forward `svc/goshop-gateway`, and check `/gateway-health`, service `/ready`, and `/metrics`.
5. Verify gRPC health for at least user/product/order/inventory services.

Deliverable:

- A concise verification report with exact commands, outputs, and environment gaps.
- Do not mark K8s complete from YAML parsing alone.

## Prompt 6: Request ID Trace QA

You are working in `/home/lzzz/MyProjects/GoShop`. Verify request ID propagation across HTTP, gRPC, and NATS after the trace work lands.

Tasks:

1. Confirm inbound HTTP accepts `X-Request-Id` or generates one when absent.
2. Confirm serviceclient gRPC calls reuse the same request id instead of creating unrelated ids.
3. Confirm internal HTTP fallback forwards the same request id.
4. Confirm outbox/NATS event payload or headers include the same request id where events are emitted from request handling.
5. Run focused Go tests plus `GOCACHE=/tmp/goshop-go-build go test ./...`.

Deliverable:

- A short report listing the exact request id observed at each hop.
- Patch only confirmed propagation bugs.
