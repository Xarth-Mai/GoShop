package handlers

import (
	"context"
	"encoding/json"
	"fmt"

	"GoShop/core"
	"GoShop/internal/inventory"
	"GoShop/internal/order"
	"GoShop/internal/promotion"
	"GoShop/models"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type NATSOutboxEvent struct {
	EventID       string `json:"event_id"`
	AggregateType string `json:"aggregate_type"`
	AggregateID   string `json:"aggregate_id"`
	EventType     string `json:"event_type"`
	Payload       string `json:"payload"`
}

type PaymentSucceededPayload struct {
	OrderID        string `json:"orderId"`
	UserID         uint   `json:"userId"`
	UserCouponID   uint   `json:"userCouponId"`
	PaymentOrderID string `json:"paymentOrderId"`
	Amount         int    `json:"amount"`
	Channel        int    `json:"channel"`
	ChannelTradeNo string `json:"channelTradeNo"`
}

type OrderCanceledPayload struct {
	OrderID      string `json:"orderId"`
	UserCouponID uint   `json:"userCouponId"`
}

type RefundSucceededPayload struct {
	RefundID    string                       `json:"refundId"`
	AfterSaleID string                       `json:"afterSaleId"`
	OrderID     string                       `json:"orderId"`
	Items       []RefundSucceededPayloadItem `json:"items"`
}

type RefundSucceededPayloadItem struct {
	SkuID       uint `json:"skuId"`
	Quantity    int  `json:"quantity"`
	OrderItemID uint `json:"orderItemId"`
	Amount      int  `json:"amount"`
}

type AfterSaleAppliedPayload struct {
	OrderID string `json:"orderId"`
	UserID  uint   `json:"userId"`
	Reason  string `json:"reason"`
	Proof   string `json:"proof"`
}

type AfterSaleRejectedPayload struct {
	OrderID string `json:"orderId"`
}

func subscribeOutboxEvent[T any](subject, queueGroup, consumerName, successLog string, handle func(NATSOutboxEvent, T) error) {
	_, err := core.RegisterSubscriber(subject, queueGroup, consumerName, func(msgData []byte) error {
		var outer NATSOutboxEvent
		if err := json.Unmarshal(msgData, &outer); err != nil {
			return err
		}

		var payload T
		if err := json.Unmarshal([]byte(outer.Payload), &payload); err != nil {
			return err
		}
		return handle(outer, payload)
	})

	if err != nil {
		core.Logger.Error("NATS 订阅注册失败", zap.String("consumer", consumerName), zap.Error(err))
	} else {
		core.Logger.Info(successLog)
	}
}

// RegisterOrderServiceSubscribers 注册订单微服务的 NATS 消费者
func RegisterOrderServiceSubscribers(ctx context.Context) {
	if core.NATSConn == nil {
		return
	}

	subject := "goshop.events.payment.paymentsucceeded"
	queueGroup := "goshop-order-service-group"
	consumerName := "order-payment-handler"

	_, err := core.RegisterSubscriber(subject, queueGroup, consumerName, func(msgData []byte) error {
		var outer NATSOutboxEvent
		if err := json.Unmarshal(msgData, &outer); err != nil {
			return err
		}

		var payload PaymentSucceededPayload
		if err := json.Unmarshal([]byte(outer.Payload), &payload); err != nil {
			return err
		}

		core.Logger.Info("订单服务收到支付成功事件，开始幂等落库", zap.String("order_id", payload.OrderID))

		// 开启订单本地事务，由 Inbox 幂等去重
		return core.DB.Transaction(func(tx *gorm.DB) error {
			return core.ProcessWithInbox(tx, outer.EventID, consumerName, func(dbTx *gorm.DB) error {
				var order models.Order
				if err := dbTx.Where("id = ?", payload.OrderID).First(&order).Error; err != nil {
					return err
				}

				fromStatus := order.Status
				order.Status = models.OrderStatusPaid
				order.PayStatus = models.PayStatusPaid
				if err := dbTx.Save(&order).Error; err != nil {
					return err
				}

				return dbTx.Create(&models.OrderStateLog{
					OrderID:      order.ID,
					FromStatus:   fromStatus,
					ToStatus:     models.OrderStatusPaid,
					OperatorType: 1, // System/User
					OperatorID:   order.UserID,
					Event:        "PaymentSucceeded",
					Remark:       fmt.Sprintf("订单通过 NATS MQ 异步确认支付成功，流水号: %s", payload.ChannelTradeNo),
				}).Error
			})
		})
	})

	if err != nil {
		core.Logger.Error("订单服务注册 NATS 订阅失败", zap.Error(err))
	} else {
		core.Logger.Info("订单服务成功注册 NATS 支付事件订阅")
	}

	subscribeOutboxEvent("goshop.events.aftersale.aftersaleapplied", queueGroup, "order-aftersale-applied-handler", "订单服务成功注册 NATS 售后申请事件订阅",
		func(outer NATSOutboxEvent, payload AfterSaleAppliedPayload) error {
			if payload.OrderID == "" || payload.UserID == 0 {
				return fmt.Errorf("AfterSaleApplied payload 缺少 orderId 或 userId")
			}
			core.Logger.Info("订单服务收到售后申请事件，标记退款申请中", zap.String("order_id", payload.OrderID))
			return core.DB.Transaction(func(tx *gorm.DB) error {
				return core.ProcessWithInbox(tx, outer.EventID, "order-aftersale-applied-handler", func(dbTx *gorm.DB) error {
					return order.NewService(dbTx).ApplyRefund(payload.OrderID, payload.UserID, payload.Reason, payload.Proof)
				})
			})
		})

	subscribeOutboxEvent("goshop.events.refund.refundsucceeded", queueGroup, "order-refund-succeeded-handler", "订单服务成功注册 NATS 退款成功事件订阅",
		func(outer NATSOutboxEvent, payload RefundSucceededPayload) error {
			if payload.OrderID == "" || len(payload.Items) == 0 {
				return fmt.Errorf("RefundSucceeded payload 缺少 orderId 或 items")
			}
			items := make([]order.RefundCompleteItem, 0, len(payload.Items))
			for _, item := range payload.Items {
				items = append(items, order.RefundCompleteItem{OrderItemID: item.OrderItemID, Amount: item.Amount})
			}
			core.Logger.Info("订单服务收到退款成功事件，完成退款状态", zap.String("order_id", payload.OrderID))
			return core.DB.Transaction(func(tx *gorm.DB) error {
				return core.ProcessWithInbox(tx, outer.EventID, "order-refund-succeeded-handler", func(dbTx *gorm.DB) error {
					return order.NewService(dbTx).CompleteRefund(payload.OrderID, items, "商家审核通过并模拟退款")
				})
			})
		})

	subscribeOutboxEvent("goshop.events.aftersale.aftersalerejected", queueGroup, "order-aftersale-rejected-handler", "订单服务成功注册 NATS 售后驳回事件订阅",
		func(outer NATSOutboxEvent, payload AfterSaleRejectedPayload) error {
			if payload.OrderID == "" {
				return fmt.Errorf("AfterSaleRejected payload 缺少 orderId")
			}
			core.Logger.Info("订单服务收到售后驳回事件，驳回退款状态", zap.String("order_id", payload.OrderID))
			return core.DB.Transaction(func(tx *gorm.DB) error {
				return core.ProcessWithInbox(tx, outer.EventID, "order-aftersale-rejected-handler", func(dbTx *gorm.DB) error {
					return order.NewService(dbTx).RejectRefund(payload.OrderID)
				})
			})
		})
}

// RegisterInventoryServiceSubscribers 注册库存微服务的 NATS 消费者
func RegisterInventoryServiceSubscribers(ctx context.Context) {
	if core.NATSConn == nil {
		return
	}

	subject := "goshop.events.payment.paymentsucceeded"
	queueGroup := "goshop-inventory-service-group"
	consumerName := "inventory-payment-handler"

	_, err := core.RegisterSubscriber(subject, queueGroup, consumerName, func(msgData []byte) error {
		var outer NATSOutboxEvent
		if err := json.Unmarshal(msgData, &outer); err != nil {
			return err
		}

		var payload PaymentSucceededPayload
		if err := json.Unmarshal([]byte(outer.Payload), &payload); err != nil {
			return err
		}

		core.Logger.Info("库存服务收到支付成功事件，确认预占库存", zap.String("order_id", payload.OrderID))

		return core.DB.Transaction(func(tx *gorm.DB) error {
			return core.ProcessWithInbox(tx, outer.EventID, consumerName, func(dbTx *gorm.DB) error {
				return inventory.NewService(dbTx).ConfirmOrderReservations(dbTx, payload.OrderID)
			})
		})
	})

	if err != nil {
		core.Logger.Error("库存服务注册 NATS 订阅失败", zap.Error(err))
	} else {
		core.Logger.Info("库存服务成功注册 NATS 支付事件订阅")
	}

	subscribeOutboxEvent("goshop.events.order.ordercanceled", queueGroup, "inventory-order-canceled-handler", "库存服务成功注册 NATS 订单取消事件订阅",
		func(outer NATSOutboxEvent, payload OrderCanceledPayload) error {
			if payload.OrderID == "" {
				return fmt.Errorf("OrderCanceled payload 缺少 orderId")
			}
			core.Logger.Info("库存服务收到订单取消事件，释放预占库存", zap.String("order_id", payload.OrderID))
			return core.DB.Transaction(func(tx *gorm.DB) error {
				return core.ProcessWithInbox(tx, outer.EventID, "inventory-order-canceled-handler", func(dbTx *gorm.DB) error {
					return inventory.NewService(dbTx).ReleaseOrderReservations(dbTx, payload.OrderID)
				})
			})
		})

	subscribeOutboxEvent("goshop.events.refund.refundsucceeded", queueGroup, "inventory-refund-succeeded-handler", "库存服务成功注册 NATS 退款成功事件订阅",
		func(outer NATSOutboxEvent, payload RefundSucceededPayload) error {
			if payload.OrderID == "" || len(payload.Items) == 0 {
				return fmt.Errorf("RefundSucceeded payload 缺少 orderId 或 items")
			}
			sourceID, err := inventory.RestockSourceID(payload.RefundID, payload.AfterSaleID)
			if err != nil {
				return err
			}
			items := make([]inventory.RestockItem, 0, len(payload.Items))
			for _, item := range payload.Items {
				items = append(items, inventory.RestockItem{SkuID: item.SkuID, Quantity: item.Quantity})
			}
			core.Logger.Info("库存服务收到退款成功事件，回补库存", zap.String("order_id", payload.OrderID))
			return core.DB.Transaction(func(tx *gorm.DB) error {
				return core.ProcessWithInbox(tx, outer.EventID, "inventory-refund-succeeded-handler", func(dbTx *gorm.DB) error {
					return inventory.NewService(dbTx).RestockItemsForOrder(dbTx, payload.OrderID, sourceID, items)
				})
			})
		})
}

// RegisterPromotionServiceSubscribers 注册营销/优惠券微服务的 NATS 消费者
func RegisterPromotionServiceSubscribers(ctx context.Context) {
	if core.NATSConn == nil {
		return
	}

	subject := "goshop.events.payment.paymentsucceeded"
	queueGroup := "goshop-promotion-service-group"
	consumerName := "promotion-payment-handler"

	_, err := core.RegisterSubscriber(subject, queueGroup, consumerName, func(msgData []byte) error {
		var outer NATSOutboxEvent
		if err := json.Unmarshal(msgData, &outer); err != nil {
			return err
		}

		var payload PaymentSucceededPayload
		if err := json.Unmarshal([]byte(outer.Payload), &payload); err != nil {
			return err
		}

		core.Logger.Info("营销服务收到支付成功事件，核销优惠券", zap.String("order_id", payload.OrderID))

		return core.DB.Transaction(func(tx *gorm.DB) error {
			return core.ProcessWithInbox(tx, outer.EventID, consumerName, func(dbTx *gorm.DB) error {
				if payload.UserCouponID == 0 {
					return nil // 没有使用优惠券，幂等退出
				}

				// 将优惠券状态置为已核销
				return promotion.NewService(dbTx).ConfirmCouponUsed(dbTx, payload.UserID, payload.UserCouponID, payload.OrderID)
			})
		})
	})

	if err != nil {
		core.Logger.Error("营销服务注册 NATS 订阅失败", zap.Error(err))
	} else {
		core.Logger.Info("营销服务成功注册 NATS 支付事件订阅")
	}

	subscribeOutboxEvent("goshop.events.order.ordercanceled", queueGroup, "promotion-order-canceled-handler", "营销服务成功注册 NATS 订单取消事件订阅",
		func(outer NATSOutboxEvent, payload OrderCanceledPayload) error {
			if payload.OrderID == "" {
				return fmt.Errorf("OrderCanceled payload 缺少 orderId")
			}
			core.Logger.Info("营销服务收到订单取消事件，释放优惠券锁", zap.String("order_id", payload.OrderID))
			return core.DB.Transaction(func(tx *gorm.DB) error {
				return core.ProcessWithInbox(tx, outer.EventID, "promotion-order-canceled-handler", func(dbTx *gorm.DB) error {
					if payload.UserCouponID == 0 {
						return nil
					}
					return promotion.NewService(dbTx).ReleaseCouponLock(dbTx, payload.UserCouponID, payload.OrderID)
				})
			})
		})
}
