# GoShop

> Go + Gin + Vue 3 实现的电商交易系统：从商品浏览、购物车、下单、支付、退款到后台运营，完整覆盖 C 端购物链路和 B 端管理链路。

🚀 **[在线演示: https://shop.lzzz.ink](https://shop.lzzz.ink)**

测试账号：`test_user` / `123456`

[接口文档](docs/swagger.yaml) · [微服务说明](docs/microservices.md) · [部署说明](docs/deployment.md)

![Go](https://img.shields.io/badge/Go-1.26.4-00ADD8?logo=go&logoColor=white)
![Gin](https://img.shields.io/badge/Gin-HTTP-008ECF)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-14+-4169E1?logo=postgresql&logoColor=white)
![Valkey](https://img.shields.io/badge/Valkey%2FRedis-7+-A41E22)
![NATS](https://img.shields.io/badge/NATS-JetStream-27AAE1)
![Vue](https://img.shields.io/badge/Vue-3-42B883?logo=vue.js&logoColor=white)
![Kubernetes](https://img.shields.io/badge/Kubernetes-Baseline-326CE5?logo=kubernetes&logoColor=white)

## 项目亮点

- **微服务拆分完整落地**：9 个 Go 服务独立进程运行，Caddy 统一网关路由，服务各自连接 `goshop_*` 独立数据库；同步调用优先 gRPC，HTTP-RPC 仅保留为测试和回滚 fallback。
- **交易一致性闭环**：普通订单覆盖价格试算、优惠券锁定、库存预占、支付回调、库存确认、售后退款；订单、支付、售后通过 Outbox/Inbox + NATS JetStream 做跨库最终一致性。
- **高并发库存链路**：秒杀和下单库存预扣走 Valkey/Redis Lua 原子脚本，先在内存层完成库存判断和扣减，避免热点 SKU 直接压垮数据库行锁。
- **延迟队列释放库存**：基于 Valkey ZSet 实现轻量延迟队列，普通订单 30 分钟、秒杀订单 15 秒超时检查，后台调度器自动取消未支付订单并回滚库存。
- **可运行、可部署、可验证**：提供本地依赖 bootstrap、微服务 smoke run、Docker 单镜像、K8s baseline 编排和 Go/Vue 回归命令。
- **前后台产品闭环**：Vue 3 前台覆盖商品、购物车、结算、订单详情；后台覆盖商品、订单、退款、财务、用户和技术引擎监控。

## 系统截图

<p>
  <img src="docs/assets/screenshots/01-home.png" alt="GoShop 首页" width="49%">
  <img src="docs/assets/screenshots/02-product-detail.png" alt="商品详情" width="49%">
</p>
<p>
  <img src="docs/assets/screenshots/07-admin-dashboard.png" alt="后台仪表盘" width="49%">
  <img src="docs/assets/screenshots/10-admin-engine.png" alt="技术引擎监控" width="49%">
</p>

<details>
<summary>查看完整截图图库（13 张）</summary>

| 前台购物链路 | 截图 |
| --- | --- |
| 首页 | ![首页](docs/assets/screenshots/01-home.png) |
| 商品详情 | ![商品详情](docs/assets/screenshots/02-product-detail.png) |
| 购物车 | ![购物车](docs/assets/screenshots/03-cart.png) |
| 地址弹窗 | ![地址弹窗](docs/assets/screenshots/04-address-modal.png) |
| 结算页 | ![结算页](docs/assets/screenshots/05-checkout.png) |
| 订单详情 | ![订单详情](docs/assets/screenshots/06-order-detail.png) |

| 后台运营链路 | 截图 |
| --- | --- |
| 仪表盘 | ![后台仪表盘](docs/assets/screenshots/07-admin-dashboard.png) |
| 商品管理 | ![商品管理](docs/assets/screenshots/08-admin-products.png) |
| 订单管理 | ![订单管理](docs/assets/screenshots/09-admin-orders.png) |
| 技术引擎 | ![技术引擎](docs/assets/screenshots/10-admin-engine.png) |
| 退款审核 | ![退款审核](docs/assets/screenshots/11-admin-refunds.png) |
| 财务看板 | ![财务看板](docs/assets/screenshots/12-admin-finance.png) |
| 用户管理 | ![用户管理](docs/assets/screenshots/13-admin-users.png) |

</details>

## 架构与核心链路

```mermaid
flowchart LR
    Browser[Web / Admin] --> Gateway[Caddy Gateway :8080]
    Gateway --> User[user :8101]
    Gateway --> Product[product :8102]
    Gateway --> Inventory[inventory :8103]
    Gateway --> Promotion[promotion :8104]
    Gateway --> Order[order :8105]
    Gateway --> Payment[payment :8106]
    Gateway --> Aftersale[aftersale :8107]
    Gateway --> Cart[cart :8108]
    Gateway --> Scheduler[scheduler :8109]

    Order <-->|gRPC first| Product
    Order <-->|gRPC first| Inventory
    Order <-->|gRPC first| Promotion
    Payment <-->|gRPC first| Order
    Aftersale <-->|gRPC first| Order
    Scheduler -->|cancel expired pending order| Order

    Inventory --> Valkey[(Valkey / Redis)]
    Scheduler --> Valkey
    User --> PG[(PostgreSQL service DBs)]
    Product --> PG
    Inventory --> PG
    Promotion --> PG
    Order --> PG
    Payment --> PG
    Aftersale --> PG
    Cart --> PG

    Order --> NATS[NATS JetStream]
    Payment --> NATS
    Aftersale --> NATS
```

### 交易主链路

1. 用户在前台选择 SKU 并提交订单。
2. checkout 服务读取地址、商品、优惠券候选项，完成价格试算。
3. order 服务锁定优惠券、调用 inventory 预占库存、创建订单和支付单。
4. payment 服务接收 mock 支付回调，幂等更新支付状态并发布支付成功事件。
5. order/inventory 消费事件确认订单和库存状态；超时未支付由 scheduler 触发取消并释放库存。
6. aftersale 服务处理退款申请和后台审核，退款成功后回补库存并更新订单状态。

## 技术栈

| 层级 | 技术 |
| --- | --- |
| 后端 | Go, Gin, GORM, gRPC, zap |
| 数据 | PostgreSQL, Valkey/Redis, NATS JetStream |
| 前端 | Vue 3, Pinia, Vue Router, Vite, TypeScript |
| 网关与部署 | Caddy, Docker, Kubernetes baseline, Cloudflare Tunnel 配置样例 |
| 工程化 | OpenAPI 静态文档、服务 smoke check、Go/Vue 单元测试 |

## 本地运行

### 1. 启动依赖与初始化数据

```bash
bash scripts/bootstrap_local_env.sh
./deploy/bootstrap.sh --seed
```

脚本会按本地环境自动处理 PostgreSQL、Valkey/Redis、NATS JetStream，并基于 `config.example.yaml` 生成本地配置。

### 2. 构建前端

```bash
cd web
bun install
bun run build
cd ..
```

### 3. 构建并启动微服务

```bash
./deploy/build.sh
./deploy/smoke_run.sh start
./deploy/smoke_run.sh check
```

访问：

- 前台与后台入口：[http://localhost:8080](http://localhost:8080)
- 网关健康检查：[http://localhost:8080/gateway-health](http://localhost:8080/gateway-health)
- 服务健康检查：[http://localhost:8080/health](http://localhost:8080/health)

停止本地服务：

```bash
./deploy/smoke_run.sh stop
```

## 部署

Docker 单镜像包含 9 个 Go 服务、前端静态资源和 Caddy 网关：

```bash
docker build -t ghcr.io/<owner>/goshop:<tag> .
docker push ghcr.io/<owner>/goshop:<tag>
```

K8s baseline 位于 `deploy/k8s/`，业务服务只暴露 ClusterIP，PostgreSQL/Valkey/NATS 第一阶段保持外置：

```bash
kubectl apply -f deploy/k8s/namespace.yaml
kubectl apply -f deploy/k8s/config.yaml
kubectl apply -f deploy/k8s/services.yaml
kubectl apply -f deploy/k8s/deployments.yaml
kubectl apply -f deploy/k8s/gateway.yaml
```

详细部署顺序、环境变量和回滚方式见 [docs/deployment.md](docs/deployment.md)。

## 验证命令

```bash
GOCACHE=/tmp/goshop-go-build go test ./...
cd web && bun run build
./deploy/build.sh
docker build -t goshop:test .
kubectl apply --dry-run=client -f deploy/k8s
./deploy/smoke_run.sh start
./deploy/smoke_run.sh check
./deploy/smoke_run.sh stop
```

## 目录结构

```text
.
├── cmd/                  # 9 个微服务入口
├── api/proto/            # 内部 gRPC 合约
├── core/                 # DB、Redis、NATS、gRPC、鉴权、指标等基础设施
├── handlers/             # HTTP API 控制器
├── internal/             # checkout/order/payment/inventory/outbox 等领域逻辑
├── models/               # GORM 数据模型
├── web/                  # Vue 3 前台与后台
├── deploy/               # Caddy、Docker、K8s、smoke run 脚本
└── docs/                 # OpenAPI、微服务、部署和测试交接文档
```

## 扩展文档

- [微服务拆分说明](docs/microservices.md)：服务端口、路由、gRPC fallback、内部契约矩阵。
- [部署说明](docs/deployment.md)：Cloudflare Tunnel、Docker、K8s baseline、检查和回滚。
- [事件说明](docs/events.md)：Outbox/Inbox 与 NATS JetStream 事件。
- [Swagger/OpenAPI](docs/swagger.yaml)：公开 HTTP API 静态规格。
- [测试交接提示词](docs/agent_test_prompts.md)：前端 E2E、微服务冒烟、Swagger QA 等非核心扩展测试。
