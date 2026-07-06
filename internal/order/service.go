package order

import (
	"fmt"
	"time"

	"GoShop/core"
	"GoShop/internal/checkout"
	"GoShop/internal/outbox"
	"GoShop/internal/serviceclient"
	"GoShop/models"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const PendingPaymentTTL = 30 * time.Minute

type CreateRequest = checkout.PreviewRequest

type CreateResult struct {
	OrderID     string
	PayExpireAt time.Time
	TotalAmount int
}

type Detail struct {
	Order        models.Order                  `json:"order"`
	StateLogs    []models.OrderStateLog        `json:"stateLogs"`
	PaymentOrder *models.PaymentOrder          `json:"paymentOrder,omitempty"`
	AfterSales   []models.AfterSaleOrder       `json:"afterSales"`
	RefundOrders []models.RefundOrder          `json:"refundOrders"`
	Reservations []models.InventoryReservation `json:"reservations"`
	Reviews      []models.ProductReview        `json:"reviews"`
}

type Service struct {
	DB *gorm.DB
}

func NewService(db *gorm.DB) Service {
	return Service{
		DB: db,
	}
}

func (s Service) CreateOrder(userID uint, req CreateRequest) (CreateResult, error) {
	var result CreateResult
	preview, err := checkout.NewService(s.DB).Calculate(userID, req)
	if err != nil {
		return result, err
	}
	if req.UserCouponID > 0 && preview.SelectedUserCouponID == 0 {
		return result, fmt.Errorf("优惠券不可用或已失效")
	}

	address, err := checkout.LoadAddressSnapshot(s.DB, userID, req.AddressID)
	if err != nil {
		return result, fmt.Errorf("收货地址不存在")
	}

	orderID := fmt.Sprintf("GS-%d-%d", time.Now().Unix(), time.Now().Nanosecond()%1000)
	payExpireAt := time.Now().Add(PendingPaymentTTL)
	items := make([]serviceclient.ReserveStockItem, 0, len(preview.Items))
	for _, item := range preview.Items {
		items = append(items, serviceclient.ReserveStockItem{SkuID: item.SkuID, Qty: item.Quantity})
	}

	orderItems := make([]models.OrderItem, 0, len(preview.Items))
	for _, item := range preview.Items {
		orderItems = append(orderItems, models.OrderItem{
			SkuID:              item.SkuID,
			Price:              item.Price,
			Quantity:           item.Quantity,
			OriginAmount:       item.OriginAmount,
			ItemDiscountAmount: item.ItemDiscountAmount,
			PayableAmount:      item.PayableAmount,
		})
	}

	if req.UserCouponID > 0 && preview.SelectedUserCouponID > 0 {
		discountAmount, err := serviceclient.LockCoupon(s.DB, userID, req.UserCouponID, orderID, preview.GoodsOriginAmount)
		if err != nil {
			return result, err
		}
		if discountAmount != preview.GoodsDiscountAmount {
			releaseCouponAfterCreateFailure(s.DB, req.UserCouponID, orderID)
			return result, fmt.Errorf("优惠券金额已变化，请重新试算")
		}
	}

	if err := serviceclient.ReserveStock(s.DB, orderID, userID, items); err != nil {
		if preview.SelectedUserCouponID > 0 {
			releaseCouponAfterCreateFailure(s.DB, preview.SelectedUserCouponID, orderID)
		}
		return result, fmt.Errorf("预占库存失败: %v", err)
	}

	receiverAddrSnapshot := address.FullAddress
	order := models.Order{
		ID:                  orderID,
		UserID:              userID,
		TotalAmount:         preview.PayableAmount,
		DiscountAmount:      preview.GoodsDiscountAmount,
		GoodsOriginAmount:   preview.GoodsOriginAmount,
		GoodsDiscountAmount: preview.GoodsDiscountAmount,
		ShippingFee:         preview.ShippingFee,
		TaxFee:              preview.TaxFee,
		PayableAmount:       preview.PayableAmount,
		Status:              models.OrderStatusPendingPayment,
		PayStatus:           models.PayStatusUnpaid,
		AfterSaleStatus:     models.AfterSaleStatusNone,
		UserCouponID:        preview.SelectedUserCouponID,
		ReceiverName:        address.ReceiverName,
		ReceiverPhone:       address.ReceiverPhone,
		ReceiverAddr:        receiverAddrSnapshot,
		PayExpireAt:         &payExpireAt,
		Items:               orderItems,
	}

	err = s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&order).Error; err != nil {
			return err
		}

		if preview.SelectedUserCouponID > 0 && preview.GoodsDiscountAmount > 0 {
			for _, item := range order.Items {
				if item.ItemDiscountAmount <= 0 {
					continue
				}
				allocation := models.OrderPromotionAllocation{
					OrderID:            order.ID,
					OrderItemID:        item.ID,
					SkuID:              item.SkuID,
					UserCouponID:       preview.SelectedUserCouponID,
					DiscountType:       1,
					DiscountAmount:     item.ItemDiscountAmount,
					AllocationSnapshot: fmt.Sprintf(`{"origin_amount":%d,"payable_amount":%d}`, item.OriginAmount, item.PayableAmount),
				}
				if err := tx.Create(&allocation).Error; err != nil {
					return err
				}
			}
		}

		if err := appendStateLog(tx, order.ID, 0, models.OrderStatusPendingPayment, userID, "ORDER_CREATED", "订单创建并预占库存"); err != nil {
			return err
		}
		if err := outbox.Publish(tx, "order", order.ID, "OrderCreated", map[string]interface{}{
			"orderId":     order.ID,
			"userId":      order.UserID,
			"totalAmount": order.TotalAmount,
			"payExpireAt": payExpireAt,
		}); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		releaseStockAfterCreateFailure(s.DB, orderID)
		if preview.SelectedUserCouponID > 0 {
			releaseCouponAfterCreateFailure(s.DB, preview.SelectedUserCouponID, orderID)
		}
		return result, err
	}

	var skuIDs []uint
	for _, item := range req.Items {
		skuIDs = append(skuIDs, item.SkuID)
	}
	if len(skuIDs) > 0 {
		if err := serviceclient.ClearCartItems(s.DB, userID, skuIDs); err != nil {
			core.Logger.Warn("清理购物车失败", zap.Uint("userId", userID), zap.Error(err))
		}
	}

	result = CreateResult{OrderID: orderID, PayExpireAt: payExpireAt, TotalAmount: preview.PayableAmount}
	return result, nil
}

func releaseCouponAfterCreateFailure(db *gorm.DB, userCouponID uint, orderID string) {
	if err := serviceclient.ReleaseCouponLock(db, userCouponID, orderID); err != nil {
		core.Logger.Warn("订单创建失败后释放优惠券失败", zap.Uint("userCouponId", userCouponID), zap.String("orderId", orderID), zap.Error(err))
	}
}

func releaseStockAfterCreateFailure(db *gorm.DB, orderID string) {
	if err := serviceclient.ReleaseStock(db, orderID); err != nil {
		core.Logger.Warn("订单创建失败后释放库存失败", zap.String("orderId", orderID), zap.Error(err))
	}
}

func (s Service) CancelPendingOrder(orderID, reason string) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Items").First(&order, "id = ?", orderID).Error; err != nil {
			return err
		}
		if order.Status != models.OrderStatusPendingPayment {
			return nil
		}

		fromStatus := order.Status
		order.Status = models.OrderStatusCanceled
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		if err := appendStateLog(tx, order.ID, fromStatus, models.OrderStatusCanceled, order.UserID, "ORDER_TIMEOUT_CANCELED", reason); err != nil {
			return err
		}
		return outbox.Publish(tx, "order", order.ID, "OrderCanceled", map[string]interface{}{
			"orderId":      order.ID,
			"userId":       order.UserID,
			"userCouponId": order.UserCouponID,
			"reason":       reason,
		})
	})
}

func (s Service) GetOrderDetail(userID uint, orderID string) (Detail, error) {
	var detail Detail
	if err := s.DB.Preload("Items").First(&detail.Order, "id = ? AND user_id = ?", orderID, userID).Error; err != nil {
		return detail, err
	}
	EnrichOrderItemSKUs(s.DB, detail.Order.Items)

	if err := s.DB.Where("order_id = ?", orderID).Order("created_at asc").Find(&detail.StateLogs).Error; err != nil {
		return detail, err
	}

	if paymentOrder, err := serviceclient.GetPaymentByOrder(s.DB, orderID); err == nil {
		detail.PaymentOrder = &paymentOrder
	}

	if afterSaleResult, err := serviceclient.GetAfterSalesByOrder(s.DB, orderID); err == nil {
		detail.AfterSales = afterSaleResult.AfterSales
		detail.RefundOrders = afterSaleResult.RefundOrders
	}

	if reservations, err := serviceclient.ListInventoryReservations(s.DB, orderID); err == nil {
		detail.Reservations = reservations
	}

	if reviews, err := serviceclient.ListReviewsByOrder(s.DB, orderID, userID); err == nil {
		detail.Reviews = reviews
	}

	return detail, nil
}

func EnrichOrdersItemSKUs(db *gorm.DB, orders []models.Order) {
	cache := make(map[uint]models.Sku)
	for i := range orders {
		enrichItemsWithCache(db, orders[i].Items, cache)
	}
}

func EnrichOrderItemSKUs(db *gorm.DB, items []models.OrderItem) {
	enrichItemsWithCache(db, items, make(map[uint]models.Sku))
}

func enrichItemsWithCache(db *gorm.DB, items []models.OrderItem, cache map[uint]models.Sku) {
	for i := range items {
		skuID := items[i].SkuID
		if sku, ok := cache[skuID]; ok {
			items[i].Sku = sku
			continue
		}
		sku, err := serviceclient.GetProductSku(db, skuID)
		if err != nil {
			continue
		}
		cache[skuID] = sku
		items[i].Sku = sku
	}
}

func appendStateLog(tx *gorm.DB, orderID string, fromStatus, toStatus int, operatorID uint, event, remark string) error {
	return tx.Create(&models.OrderStateLog{
		OrderID:      orderID,
		FromStatus:   fromStatus,
		ToStatus:     toStatus,
		OperatorType: 1,
		OperatorID:   operatorID,
		Event:        event,
		Remark:       remark,
	}).Error
}

func (s Service) ShipOrder(orderID, trackingNo, carrier string) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ?", orderID).Error; err != nil {
			return err
		}
		if order.Status != models.OrderStatusPaid && order.Status != models.OrderStatusRefundRejected {
			return fmt.Errorf("当前订单状态不支持发货")
		}
		fromStatus := order.Status
		order.Status = models.OrderStatusShipped
		order.TrackingNo = trackingNo
		order.Carrier = carrier
		now := time.Now()
		order.ShippedAt = &now
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		return appendStateLog(tx, order.ID, fromStatus, models.OrderStatusShipped, 0, "ORDER_SHIPPED", "订单发货")
	})
}

type SeckillCreateRequest struct {
	OrderID     string
	UserID      uint
	SkuID       uint
	Price       int
	Quantity    int
	PayExpireAt time.Time
}

type RefundCompleteItem struct {
	OrderItemID uint
	Amount      int
}

func (s Service) ListExpiredPendingOrders(limit int) ([]string, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	var orders []models.Order
	if err := s.DB.Select("id").
		Where("status = ? AND pay_expire_at IS NOT NULL AND pay_expire_at < ?", models.OrderStatusPendingPayment, time.Now()).
		Limit(limit).
		Find(&orders).Error; err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(orders))
	for _, order := range orders {
		ids = append(ids, order.ID)
	}
	return ids, nil
}

func (s Service) CreateSeckillOrder(req SeckillCreateRequest) error {
	if req.OrderID == "" || req.UserID == 0 || req.SkuID == 0 || req.Price <= 0 || req.Quantity <= 0 {
		return fmt.Errorf("invalid seckill order request")
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var existing models.Order
		if err := tx.First(&existing, "id = ?", req.OrderID).Error; err == nil {
			return nil
		} else if err != gorm.ErrRecordNotFound {
			return err
		}

		total := req.Price * req.Quantity
		order := models.Order{
			ID:                req.OrderID,
			UserID:            req.UserID,
			TotalAmount:       total,
			GoodsOriginAmount: total,
			PayableAmount:     total,
			Status:            models.OrderStatusPendingPayment,
			PayStatus:         models.PayStatusUnpaid,
			AfterSaleStatus:   models.AfterSaleStatusNone,
			ReceiverName:      "秒杀快捷收货",
			ReceiverPhone:     "13800000000",
			ReceiverAddr:      "虚拟网络秒杀节点",
			PayExpireAt:       &req.PayExpireAt,
			Items: []models.OrderItem{{
				SkuID:         req.SkuID,
				Price:         req.Price,
				Quantity:      req.Quantity,
				OriginAmount:  total,
				PayableAmount: total,
			}},
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		return tx.Create(&models.OrderStateLog{
			OrderID:      req.OrderID,
			ToStatus:     models.OrderStatusPendingPayment,
			OperatorType: 1,
			OperatorID:   req.UserID,
			Event:        "SECKILL_ORDER_CREATED",
			Remark:       "秒杀订单创建并预扣 Redis 库存",
		}).Error
	})
}

func (s Service) CompleteRefund(orderID string, items []RefundCompleteItem, remark string) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ?", orderID).Error; err != nil {
			return err
		}
		if order.AfterSaleStatus == models.AfterSaleStatusRefunded && (order.PayStatus == models.PayStatusRefunded || order.PayStatus == models.PayStatusPartialRefunded) {
			return nil
		}
		for _, item := range items {
			result := tx.Model(&models.OrderItem{}).
				Where("id = ? AND order_id = ? AND refunded_amount + ? <= payable_amount", item.OrderItemID, orderID, item.Amount).
				Update("refunded_amount", gorm.Expr("refunded_amount + ?", item.Amount))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return fmt.Errorf("订单行 %d 可退金额不足", item.OrderItemID)
			}
		}

		var totalRefunded int64
		if err := tx.Model(&models.OrderItem{}).
			Where("order_id = ?", orderID).
			Select("COALESCE(SUM(refunded_amount), 0)").
			Scan(&totalRefunded).Error; err != nil {
			return err
		}
		fromStatus := order.Status
		if int(totalRefunded) >= order.TotalAmount {
			order.Status = models.OrderStatusRefunded
			order.PayStatus = models.PayStatusRefunded
		} else {
			if order.CompletedAt != nil {
				order.Status = models.OrderStatusCompleted
			} else if order.ShippedAt != nil {
				order.Status = models.OrderStatusShipped
			} else {
				order.Status = models.OrderStatusPaid
			}
			order.PayStatus = models.PayStatusPartialRefunded
		}
		order.AfterSaleStatus = models.AfterSaleStatusRefunded
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		return appendStateLog(tx, order.ID, fromStatus, order.Status, 0, "AFTERSALE_APPROVED", remark)
	})
}

func (s Service) ApplyRefund(orderID string, userID uint, reason, proof string) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ? AND user_id = ?", orderID, userID).Error; err != nil {
			return err
		}
		if order.Status == models.OrderStatusRefundApplying || order.AfterSaleStatus == models.AfterSaleStatusApplying {
			return nil
		}
		if (order.Status != models.OrderStatusPaid && order.Status != models.OrderStatusShipped && order.Status != models.OrderStatusCompleted && order.Status != models.OrderStatusRefundRejected) || (order.PayStatus != models.PayStatusPaid && order.PayStatus != models.PayStatusPartialRefunded) {
			return fmt.Errorf("该订单当前状态不支持申请退款")
		}
		fromStatus := order.Status
		order.Status = models.OrderStatusRefundApplying
		order.AfterSaleStatus = models.AfterSaleStatusApplying
		order.RefundReason = reason
		order.RefundProof = proof
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		return appendStateLog(tx, order.ID, fromStatus, models.OrderStatusRefundApplying, userID, "AFTERSALE_APPLIED", reason)
	})
}

func (s Service) RejectRefund(orderID string) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ?", orderID).Error; err != nil {
			return err
		}
		if order.AfterSaleStatus == models.AfterSaleStatusRejected {
			return nil
		}
		fromStatus := order.Status
		order.Status = models.OrderStatusRefundRejected
		order.AfterSaleStatus = models.AfterSaleStatusRejected
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		return appendStateLog(tx, order.ID, fromStatus, models.OrderStatusRefundRejected, 0, "AFTERSALE_REJECTED", "商家拒绝退款申请")
	})
}

func (s Service) ConfirmReceive(orderID string) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ?", orderID).Error; err != nil {
			return err
		}
		if order.Status != models.OrderStatusShipped && (order.Status != models.OrderStatusRefundRejected || order.ShippedAt == nil) {
			return fmt.Errorf("当前订单状态不支持确认收货")
		}
		fromStatus := order.Status
		order.Status = models.OrderStatusCompleted
		now := time.Now()
		order.CompletedAt = &now
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		return appendStateLog(tx, order.ID, fromStatus, models.OrderStatusCompleted, order.UserID, "ORDER_COMPLETED", "确认收货")
	})
}
