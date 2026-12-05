# 综合实践 2：AI 推荐与软件测试

保留现有 9 个 Go 微服务、前后台业务和交易一致性设计。新增能力直接集成现有商品服务、订单服务和 Vue 3 页面，不引入独立应用、模型框架或数据库。

## AI 智能购物助手

商城首页登录后可输入购物需求及可选最高预算。商品服务从 PostgreSQL 查询最多 100 件上架且具有有效价格 SKU 的商品；有预算时仅保留预算内 SKU。调用 OpenAI-compatible Chat Completions API，请模型按需求选择最多 3 件商品。服务端验证模型返回的 ID 属于候选集合、去重，并直接使用数据库商品名称和最低候选价格。推荐理由是模型生成文本，不承诺实际库存、优惠或最终成交价。

在商品服务进程配置环境变量（实际 API Key 由部署者安全注入，禁止提交）：

```sh
export GOSHOP_AI_BASE_URL=https://api.deepseek.com/v1
export GOSHOP_AI_MODEL=deepseek-chat
# GOSHOP_AI_API_KEY 通过受保护的运行环境设置
```

Base URL 应包含供应商需要的版本路径但不包含 /chat/completions。建议使用 HTTPS；私有兼容服务也可以配置。未配置时返回 503，不返回伪造的 AI 结果。网络和模型超时 25 秒，不进行自动重试。AI 接口使用现有 JWT、限流和请求签名，并限制每账号 10 秒一次、每商品服务进程最多 4 个并发模型请求，单次最大输出 1024 tokens。模型仅获得用户主动输入的购物需求和商品目录，不发送用户身份、地址、订单或支付信息。

## 测试故障

使用与生产分离的数据库及 Valkey/Redis，并在商品服务与订单服务所在的**隔离测试环境**启动前配置：

```sh
export GOSHOP_ENABLE_TEST_FAULTS=true
```

同时要求 config.yaml 的 server.mode 为 debug；release 模式永远关闭故障。生产部署不得设置该变量。两个服务需共享同一测试 Valkey/Redis DB。进入管理员后台「技术引擎」，可以刷新、保存、全部关闭以下开关：

- 商品列表延迟：GET /api/products 增加 2 秒。
- 商品列表异常：GET /api/products 返回 HTTP 500。
- 结算金额错误：POST /api/checkout/preview 的 payableAmount 增加 100 分；只改返回值，不影响订单创建、扣库存、支付或真实交易数据。

配置写入一个 Redis key，15 分钟自动过期，关闭全部开关会删除该 key。只有管理员可以读取或修改控制接口。未启用或缓存不可用时故障注入默认关闭。建议一次启用一项并记录开启前后请求结果、响应时间和关闭后的结果。

本次历史 Go CI 证据对应旧提交，不代表新增 AI 或故障开关已经过运行验证。新增模块需要实际配置模型和隔离测试环境后演示。
