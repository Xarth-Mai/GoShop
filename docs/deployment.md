# GoShop 部署说明

## 运行拓扑

```text
Browser
  -> Cloudflare Edge
  -> cloudflared outbound tunnel
  -> Caddy 127.0.0.1:8080
  -> GoShop services 127.0.0.1:8101-8109
```

Caddy 只使用 `deploy/Caddyfile.microservices`。根目录不再保留 Caddy 配置。

## 文件

- `deploy/Caddyfile.microservices`：唯一 Caddy 网关配置，负责静态前端和公开 HTTP API 反代。
- `deploy/systemd/goshop@.service`：9 个 GoShop 服务共用的 systemd 模板。
- `deploy/systemd/cloudflared-goshop.service`：Cloudflare Tunnel unit，继续单独保留。
- `deploy/smoke_run.sh`：本地微服务冒烟脚本，启动 Caddy 时同样使用 `deploy/Caddyfile.microservices`。

## 构建

```bash
./deploy/build.sh
cd web
bun run build
cd ..
```

部署到主机时按这个目录形态放置：

```bash
sudo mkdir -p /opt/goshop/bin /opt/goshop/web
sudo cp -r bin config.yaml web/dist /opt/goshop/
sudo install -D -m 0644 deploy/Caddyfile.microservices /etc/caddy/Caddyfile
```

`deploy/Caddyfile.microservices` 默认从 `/opt/goshop/web/dist` 托管前端。

## Caddy 网关变量

这些变量只给公开 HTTP 网关反代使用，不作为服务间调用配置：

```bash
GOSHOP_WEB_ROOT=/opt/goshop/web/dist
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

服务间同步调用只走 gRPC，按需配置 `GOSHOP_*_GRPC_ADDR`。

## systemd

安装 unit：

```bash
sudo install -D -m 0644 deploy/systemd/goshop@.service /etc/systemd/system/goshop@.service
sudo install -D -m 0644 deploy/systemd/cloudflared-goshop.service /etc/systemd/system/cloudflared-goshop.service
sudo systemctl daemon-reload
```

启动 9 个 GoShop 服务：

```bash
sudo systemctl enable --now goshop@user.service
sudo systemctl enable --now goshop@product.service
sudo systemctl enable --now goshop@inventory.service
sudo systemctl enable --now goshop@promotion.service
sudo systemctl enable --now goshop@order.service
sudo systemctl enable --now goshop@payment.service
sudo systemctl enable --now goshop@aftersale.service
sudo systemctl enable --now goshop@cart.service
sudo systemctl enable --now goshop@scheduler.service
```

查看状态：

```bash
systemctl status 'goshop@*.service'
journalctl -u 'goshop@*.service' -f
```

Cloudflare Tunnel：

```bash
sudo install -D -m 0644 deploy/cloudflared/config.yml /etc/cloudflared/config.yml
sudo systemctl enable --now cloudflared-goshop.service
```

## 本地冒烟

```bash
./deploy/build.sh
./deploy/smoke_run.sh start
./deploy/smoke_run.sh status
./deploy/smoke_run.sh check
./deploy/smoke_run.sh stop
```

本地 Caddy 会用 `deploy/Caddyfile.microservices`，并把 `GOSHOP_WEB_ROOT` 指到当前仓库的 `web/dist`。

## K8s

`deploy/k8s/` 本轮不处理。本机没有 K8s 环境，真实部署和 dry-run 验证都跳过；本文档不要求运行 `kubectl`。
