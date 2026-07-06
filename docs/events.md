# GoShop 微服务事件总线目录 (Event Catalog)

本项目在微服务形态下基于 **NATS JetStream** 实现高可用的异步事件驱动。为保障跨微服务的事务最终一致性，采用 **Outbox 模式** 进行事件可靠发布，并在消费端使用 **Inbox 模式**（利用本地 `inbox_events` 幂等去重表）防御重复消费。

---

## 核心事件清单

### 1. PaymentSucceeded (支付成功事件)

* **事件主题 (Subject)**：`goshop.events.payment.paymentsucceeded`
* **发布者 (Publisher)**：`goshop-payment-service`（在收到支付通道的成功回调，或完成 Mock 支付后产生）
* **订阅消费方 (Subscribers)**：
  1. **`goshop-order-service`**（`goshop-order-service-group`）：
     * **逻辑描述**：接收支付成功事件，将订单状态更新为 `已支付` (`models.OrderStatusPaid`)，并记录 OrderStateLog 状态变更日志。
  2. **`goshop-inventory-service`**（`goshop-inventory-service-group`）：
     * **逻辑描述**：确认预占库存，将对应的 `InventoryReservation` 记录状态由 `Reserved` 翻转为 `Confirmed`。同时扣减 SkuInventory.Reserved 预占值，增加 SkuInventory.Sold 销量。
  3. **`goshop-promotion-service`**（`goshop-promotion-service-group`）：
     * **逻辑描述**：将该订单锁定的用户优惠券 `UserCoupon` 的状态由 `Locked` 更新为 `Used`，并填入核销时间。
* **事件 Payload 结构**：
  ```json
  {
    "paymentOrderId": "PAY-ORDER-10001",
    "orderId": "ORD-10001",
    "userId": 1,
    "userCouponId": 12,
    "amount": 79800,
    "channel": 4,
    "channelTradeNo": "MOCK-ORD-10001"
  }
  ```
* **防重幂等策略**：各订阅端在本地事务中将 NATS 外层包裹的 `event_id` 与消费组名称共同记录至 `inbox_events` 数据库去重表中，防止重复入账或重复扣减。

---

### 2. OrderCreated (订单创建事件)

* **事件主题 (Subject)**：`goshop.events.order.ordercreated`
* **发布者 (Publisher)**：`goshop-order-service`（用户下单成功，本地事务提交后发布）
* **订阅消费方 (Subscribers)**：
  * 目前作为扩展通道（可支撑发送下单成功提醒、生成用户画像等辅助运营流程）。
* **事件 Payload 结构**：
  ```json
  {
    "orderId": "ORD-10001",
    "userId": 1,
    "totalAmount": 79800
  }
  ```

---

### 3. OrderCanceled (订单取消事件)

* **事件主题 (Subject)**：`goshop.events.order.ordercanceled`
* **发布者 (Publisher)**：`goshop-order-service`（超时未支付自动取消订单，或用户手动取消订单后发布）
* **订阅消费方 (Subscribers)**：
  1. **`goshop-inventory-service`**（`goshop-inventory-service-group`）：
     * **逻辑描述**：释放仍处于 `Reserved` 状态的库存预占记录，重复消费或已释放记录直接成功。
  2. **`goshop-promotion-service`**（`goshop-promotion-service-group`）：
     * **逻辑描述**：当 `userCouponId > 0` 时释放当前订单锁定的用户优惠券；未使用优惠券时直接成功。
* **事件 Payload 结构**：
  ```json
  {
    "orderId": "ORD-10001",
    "userId": 1,
    "userCouponId": 12,
    "reason": "支付超时自动取消"
  }
  ```

---

### 4. AfterSaleApplied (售后申请事件)

* **事件主题 (Subject)**：`goshop.events.aftersale.aftersaleapplied`
* **发布者 (Publisher)**：`goshop-aftersale-service`（用户在客户端发起退款/退货退款申请后产生）
* **订阅消费方 (Subscribers)**：
  1. **`goshop-order-service`**（`goshop-order-service-group`）：
     * **逻辑描述**：将订单标记为退款申请中，重复当前申请稳定成功。
* **事件 Payload 结构**：
  ```json
  {
    "afterSaleId": "AFS-10001",
    "orderId": "ORD-10001",
    "userId": 1,
    "applyAmount": 79800,
    "reason": "不想要了",
    "proof": "https://example.com/proof.jpg"
  }
  ```

---

### 5. RefundSucceeded (退款成功事件)

* **事件主题 (Subject)**：`goshop.events.refund.refundsucceeded`
* **发布者 (Publisher)**：`goshop-aftersale-service`（管理员审批通过退款并成功写入售后、退款单和财务分录后发布）
* **订阅消费方 (Subscribers)**：
  1. **`goshop-order-service`**（`goshop-order-service-group`）：
     * **逻辑描述**：按 `items[].orderItemId + amount` 更新订单退款金额与订单退款状态。
  2. **`goshop-inventory-service`**（`goshop-inventory-service-group`）：
     * **逻辑描述**：按 `refundId/afterSaleId + skuId` 幂等回补已售库存。
* **事件 Payload 结构**：
  ```json
  {
    "refundId": "REF-10001",
    "afterSaleId": "AFS-10001",
    "orderId": "ORD-10001",
    "amount": 79800,
    "items": [
      {
        "orderItemId": 1,
        "skuId": 1,
        "quantity": 1,
        "amount": 39900
      }
    ]
  }
  ```

---

### 6. AfterSaleRejected (售后申请驳回事件)

* **事件主题 (Subject)**：`goshop.events.aftersale.aftersalerejected`
* **发布者 (Publisher)**：`goshop-aftersale-service`（运营人员审核驳回用户的售后退款申请后发布）
* **订阅消费方 (Subscribers)**：
  1. **`goshop-order-service`**（`goshop-order-service-group`）：
     * **逻辑描述**：驳回订单退款状态，重复驳回稳定成功。
* **事件 Payload 结构**：
  ```json
  {
    "afterSaleId": "AFS-10001",
    "orderId": "ORD-10001"
  }
  ```

---

## 最终一致性与重试/死信策略

1. **发布重试 (Outbox Retry)**：
   * 消息发布协程每隔 `1 秒` 扫描一次 `next_retry_at <= NOW` 且 `status = Pending` 的事件。
   * 如果由于 NATS 服务抖动造成发布失败，系统捕获报错并更新 `error_message` 字段，累加 `retry_count`，同时将 `next_retry_at` 推迟 `30 秒`，实现指数或平滑退避重试。
   * 故障恢复后，重试发布自动恢复，保证消息 100% 投递到 NATS 消息总线。
2. **消费幂等 (Inbox Deduplication)**：
   * 消息消费者必须强制通过 `core.ProcessWithInbox` 包装业务逻辑，保证在本地业务事务中原子性地校验与写入 `inbox_events` 表。
   * 当收到重复消息时，由于 `inbox_events` 中已存在相应的 `event_id` 记录，直接抛弃本次消费并返回 `nil`，实现消费端的安全性与幂等去重。
