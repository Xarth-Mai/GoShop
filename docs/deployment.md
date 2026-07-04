# GoShop Deployment Notes

## Topology

```text
Browser
  -> Cloudflare Edge
  -> cloudflared outbound tunnel
  -> Caddy 127.0.0.1:8080
  -> GoShop services on 127.0.0.1:8101-8109
```

The server does not need public inbound 80/443 access when using Cloudflare Tunnel. Caddy listens locally and routes API paths to the service processes.
Caddy's own lightweight probe is `/gateway-health`; `/health` is forwarded to `goshop-scheduler-service` so service JSON health checks are not hidden by the gateway.

## Files

- `deploy/Caddyfile.microservices`: local Caddy reverse proxy and static frontend hosting.
- `deploy/cloudflared/config.yml`: tunnel ingress example.
- `deploy/systemd/*.service`: service manager examples for GoShop processes and cloudflared.

## Build And Install Shape

```bash
mkdir -p /opt/goshop/bin
go build -o /opt/goshop/bin/goshop-user-service ./cmd/goshop-user-service
go build -o /opt/goshop/bin/goshop-product-service ./cmd/goshop-product-service
go build -o /opt/goshop/bin/goshop-inventory-service ./cmd/goshop-inventory-service
go build -o /opt/goshop/bin/goshop-promotion-service ./cmd/goshop-promotion-service
go build -o /opt/goshop/bin/goshop-order-service ./cmd/goshop-order-service
go build -o /opt/goshop/bin/goshop-payment-service ./cmd/goshop-payment-service
go build -o /opt/goshop/bin/goshop-aftersale-service ./cmd/goshop-aftersale-service
go build -o /opt/goshop/bin/goshop-cart-service ./cmd/goshop-cart-service
go build -o /opt/goshop/bin/goshop-scheduler-service ./cmd/goshop-scheduler-service
```

Copy `config.yaml`, `web/dist`, `deploy/Caddyfile.microservices`, and the relevant systemd units to the target host. Update hostnames in `deploy/cloudflared/config.yml` before use.
Use `/opt/goshop` as the deployment root; `deploy/Caddyfile.microservices` serves static files from `/opt/goshop/web/dist`.

## Local Build & Smoke Run (本地一键构建与冒烟测试)

项目在 `deploy/` 目录提供了辅助脚本，用于在本地快速构建和测试微服务集群：

1. **一键构建所有微服务**：

   ```bash
   ./deploy/build.sh
   ```

   该脚本会自动编译所有 9 个微服务并将可执行二进制文件输出到本地的 `bin/` 目录。

2. **后台并发拉起所有微服务**：

   ```bash
   ./deploy/smoke_run.sh start
   ```

   它会使用 `nohup` 在后台并发启动所有微服务，并将日志重定向输出到 `logs/goshop-*-service.log`。

3. **查看微服务进程运行状态**：

   ```bash
   ./deploy/smoke_run.sh status
   ```

4. **执行最小 smoke check**：

   ```bash
   ./deploy/smoke_run.sh check
   ```

   该命令检查 PID、服务端口、各服务 `/health`、NATS `4222` 端口，以及 `logs/*.log` 中的常见致命关键字。`curl` 或 `nc` 不存在时会降级或跳过对应检查。

5. **一键清理并停止所有微服务**：

   ```bash
   ./deploy/smoke_run.sh stop
   ```

## Security Boundary

- Bind Caddy and GoShop services to loopback or private interfaces.
- Keep PostgreSQL and Redis private to the host or private network.
- Protect `admin.shop.example.com` with Cloudflare Access and keep app-level RBAC enabled.
- Keep the browser HMAC signing key treated as a demo integrity mechanism, not as a strong security boundary.

## Kubernetes Baseline

`deploy/k8s/` provides the first Kubernetes shape for the gRPC migration phase. It deliberately keeps PostgreSQL, Valkey, and NATS outside the cluster so the first rollout only moves GoShop services and the Caddy gateway.

### Image

Build one image that contains all Go service binaries, the Vue static files, and Caddy:

```bash
docker build -t ghcr.io/<owner>/goshop:<tag> .
docker push ghcr.io/<owner>/goshop:<tag>
```

Then replace `ghcr.io/your-org/goshop:latest` in `deploy/k8s/*.yaml` with the pushed image.

### External Dependencies

Before applying manifests, edit `deploy/k8s/config.yaml`:

- `GOSHOP_POSTGRES_HOST`, `GOSHOP_POSTGRES_PORT`, `GOSHOP_POSTGRES_USER`, `GOSHOP_DB_NAME_PREFIX`
- `GOSHOP_REDIS_ADDR`
- `GOSHOP_NATS_URL`
- `GOSHOP_*_GRPC_ADDR` if service DNS names differ from the default manifests
- `GOSHOP_*_HTTP_ADDR` if Service names or HTTP ports differ; remaining HTTP-RPC and fallback calls use these addresses in Kubernetes

Update `goshop-secret` in the same file or create it separately with your secret manager:

- `GOSHOP_INTERNAL_TOKEN`
- `GOSHOP_JWT_SECRET`
- `GOSHOP_DB_PASSWORD`
- `GOSHOP_REDIS_PASSWORD`

The application loads `/app/config/config.yaml`, then explicit `GOSHOP_*` environment variables override sensitive values and external middleware addresses. If one service needs a fully custom database DSN, set `GOSHOP_<SERVICE>_DB_DSN`, for example `GOSHOP_ORDER_DB_DSN`.

### Apply Order

```bash
kubectl apply -f deploy/k8s/namespace.yaml
kubectl apply -f deploy/k8s/config.yaml
kubectl apply -f deploy/k8s/services.yaml
kubectl apply -f deploy/k8s/deployments.yaml
kubectl apply -f deploy/k8s/gateway.yaml
```

Only `goshop-gateway` is exposed externally. All business services are `ClusterIP` and expose both HTTP and gRPC inside the cluster.

### Checks

```bash
kubectl -n goshop get pods,svc
kubectl -n goshop rollout status deploy/goshop-user-service
kubectl -n goshop rollout status deploy/goshop-gateway
kubectl -n goshop port-forward svc/goshop-gateway 8080:80
curl -f http://127.0.0.1:8080/gateway-health
```

Each service uses `/ready` for readiness and `/health` for liveness. `/ready` returns `503` until database, Valkey, and NATS are reachable.
The gRPC server also registers the standard gRPC health service. After port-forwarding a service, verify it with `grpcurl` when available:

```bash
kubectl -n goshop port-forward svc/goshop-order-service 9105:9105
grpcurl -plaintext 127.0.0.1:9105 grpc.health.v1.Health/Check
```

Gateway `/gateway-health` only proves Caddy is alive; it does not prove every backend is ready.

### Rollback

For an image rollback:

```bash
kubectl -n goshop set image deploy/goshop-order-service service=ghcr.io/<owner>/goshop:<old-tag>
kubectl -n goshop rollout undo deploy/goshop-order-service
```

For a full K8s baseline rollback, remove the manifests while keeping external middleware intact:

```bash
kubectl delete -f deploy/k8s/gateway.yaml
kubectl delete -f deploy/k8s/deployments.yaml
kubectl delete -f deploy/k8s/services.yaml
kubectl delete -f deploy/k8s/config.yaml
```
