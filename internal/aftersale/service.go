package aftersale

import (
	"fmt"
	"time"

	"GoShop/api/gen/orderpb"
	"GoShop/core"
	"GoShop/internal/outbox"
	"GoShop/internal/payment"
	"GoShop/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ApplyRequest struct {
	Type         int
	RefundReason string
	RefundProof  string
	Items        []ApplyItem
}

type ApplyItem struct {
	OrderItemID uint
	Quantity    int
}

type AuditRequest struct {
	Action string
}

type Service struct {
	DB *gorm.DB
}

func NewService(db *gorm.DB) Service {
	return Service{DB: db}
}

type orderRefundSource struct {
	OrderID         string            `json:"orderId"`
	UserID          uint              `json:"userId"`
	TotalAmount     int               `json:"totalAmount"`
	Status          int               `json:"status"`
	PayStatus       int               `json:"payStatus"`
	AfterSaleStatus int               `json:"afterSaleStatus"`
	Items           []orderRefundItem `json:"items"`
}

type orderRefundItem struct {
	OrderItemID      uint `json:"orderItemId"`
	SkuID            uint `json:"skuId"`
	Quantity         int  `json:"quantity"`
	PayableAmount    int  `json:"payableAmount"`
	RefundedAmount   int  `json:"refundedAmount"`
	RefundableQty    int  `json:"refundableQuantity"`
	RefundableAmount int  `json:"refundableAmount"`
}

type refundSucceededItem struct {
	OrderItemID uint `json:"orderItemId"`
	SkuID       uint `json:"skuId"`
	Quantity    int  `json:"quantity"`
	Amount      int  `json:"amount"`
}

func (s Service) ApplyRefund(userID uint, orderID string, req ApplyRequest) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		existing, err := findApplyingAfterSale(tx, userID, orderID)
		if err != nil {
			return err
		}
		if existing.ID != "" {
			return nil
		}

		order, err := loadOrderRefundSource(tx, userID, orderID)
		if err != nil {
			return err
		}
		if err := applyLocalRefundProgress(tx, order.OrderID, order.Items); err != nil {
			return err
		}
		if (order.Status != models.OrderStatusPaid && order.Status != models.OrderStatusShipped && order.Status != models.OrderStatusCompleted && order.Status != models.OrderStatusRefundRejected) || (order.PayStatus != models.PayStatusPaid && order.PayStatus != models.PayStatusPartialRefunded) {
			return fmt.Errorf("该订单当前状态不支持申请退款")
		}
		existing, err = findApplyingAfterSale(tx, userID, order.OrderID)
		if err != nil {
			return err
		}
		if existing.ID != "" {
			return nil
		}

		afterSaleID := fmt.Sprintf("AS-%s-%d", order.OrderID, time.Now().UnixNano()%1000000)
		afterSale := models.AfterSaleOrder{
			ID:             afterSaleID,
			OrderID:        order.OrderID,
			UserID:         userID,
			Type:           req.Type,
			Status:         models.AfterSaleStatusApplying,
			Reason:         req.RefundReason,
			ProofURLs:      req.RefundProof,
			ApprovedAmount: 0,
		}
		if afterSale.Type == 0 {
			afterSale.Type = 1
		}

		itemsByID := make(map[uint]orderRefundItem, len(order.Items))
		for _, item := range order.Items {
			itemsByID[item.OrderItemID] = item
		}

		fullOrderRefund := len(req.Items) == 0
		if fullOrderRefund {
			afterSale.ApplyAmount = remainingOrderRefundAmount(tx, order)
			if afterSale.ApplyAmount <= 0 {
				return fmt.Errorf("该订单已无可退金额")
			}
			for _, item := range order.Items {
				maxRefundable := item.RefundableAmount
				if maxRefundable < 0 {
					maxRefundable = 0
				}
				if maxRefundable == 0 {
					continue
				}
				afterSale.Items = append(afterSale.Items, models.AfterSaleItem{
					AfterSaleID:         afterSaleID,
					OrderItemID:         item.OrderItemID,
					SkuID:               item.SkuID,
					Quantity:            item.RefundableQty,
					MaxRefundableAmount: maxRefundable,
					ApplyAmount:         maxRefundable,
				})
			}
		} else {
			for _, reqItem := range req.Items {
				item, ok := itemsByID[reqItem.OrderItemID]
				if !ok {
					return fmt.Errorf("退款商品不属于该订单")
				}
				maxRefundable := item.RefundableAmount
				if maxRefundable <= 0 {
					return fmt.Errorf("订单行 %d 已无可退金额", item.OrderItemID)
				}
				maxQuantity := item.RefundableQty
				if reqItem.Quantity <= 0 || reqItem.Quantity > maxQuantity {
					return fmt.Errorf("退款数量不合法")
				}
				applyAmount := item.PayableAmount * reqItem.Quantity / item.Quantity
				if applyAmount <= 0 {
					applyAmount = maxRefundable
				}
				if applyAmount > maxRefundable {
					applyAmount = maxRefundable
				}
				afterSale.ApplyAmount += applyAmount
				afterSale.Items = append(afterSale.Items, models.AfterSaleItem{
					AfterSaleID:         afterSaleID,
					OrderItemID:         item.OrderItemID,
					SkuID:               item.SkuID,
					Quantity:            reqItem.Quantity,
					MaxRefundableAmount: maxRefundable,
					ApplyAmount:         applyAmount,
				})
			}
		}
		remainingAmount := remainingOrderRefundAmount(tx, order)
		if afterSale.ApplyAmount > remainingAmount {
			afterSale.ApplyAmount = remainingAmount
		}
		if len(afterSale.Items) == 0 || afterSale.ApplyAmount <= 0 {
			return fmt.Errorf("该订单已无可退商品或金额已超上限")
		}
		items := afterSale.Items
		afterSale.Items = nil
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&afterSale)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		if len(items) > 0 {
			if err := tx.Create(&items).Error; err != nil {
				return err
			}
		}

		return outbox.Publish(tx, "aftersale", afterSale.ID, "AfterSaleApplied", map[string]interface{}{
			"afterSaleId": afterSale.ID,
			"orderId":     order.OrderID,
			"userId":      userID,
			"applyAmount": afterSale.ApplyAmount,
			"reason":      req.RefundReason,
			"proof":       req.RefundProof,
		})
	})
}

func (s Service) AuditRefund(orderID string, req AuditRequest) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		switch req.Action {
		case "approve":
			return s.approve(tx, orderID)
		case "reject":
			return s.reject(tx, orderID)
		default:
			return fmt.Errorf("无效的操作指令")
		}
	})
}

func (s Service) approve(tx *gorm.DB, orderID string) error {
	var afterSale models.AfterSaleOrder
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Items").Where("order_id = ? AND status = ?", orderID, models.AfterSaleStatusApplying).First(&afterSale).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			var done models.AfterSaleOrder
			if doneErr := tx.Where("order_id = ? AND status = ?", orderID, models.AfterSaleStatusRefunded).First(&done).Error; doneErr == nil {
				return nil
			}
			return nil
		}
		return err
	}

	order, err := loadOrderRefundSource(tx, afterSale.UserID, orderID)
	if err != nil {
		return err
	}

	now := time.Now()
	refundID, channelRefundNo := payment.ProcessMockRefund(afterSale.ID)
	refund := models.RefundOrder{
		ID:              refundID,
		PaymentOrderID:  payment.PaymentOrderID(order.OrderID),
		OrderID:         order.OrderID,
		AfterSaleID:     afterSale.ID,
		Amount:          afterSale.ApplyAmount,
		Reason:          afterSale.Reason,
		Status:          models.RefundStatusSuccess,
		ChannelRefundNo: channelRefundNo,
		IdempotencyKey:  "mock:refund:" + afterSale.ID,
		RefundedAt:      &now,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&refund).Error; err != nil {
		return err
	}

	afterSale.Status = models.AfterSaleStatusRefunded
	afterSale.ApprovedAmount = refund.Amount
	afterSale.RefundID = refund.ID
	if err := tx.Save(&afterSale).Error; err != nil {
		return err
	}
	for _, item := range afterSale.Items {
		if err := tx.Model(&models.AfterSaleItem{}).Where("id = ?", item.ID).Update("approved_amount", item.ApplyAmount).Error; err != nil {
			return err
		}
	}

	eventItems := make([]refundSucceededItem, 0, len(afterSale.Items))
	for _, item := range afterSale.Items {
		eventItems = append(eventItems, refundSucceededItem{
			OrderItemID: item.OrderItemID,
			SkuID:       item.SkuID,
			Quantity:    item.Quantity,
			Amount:      item.ApplyAmount,
		})
	}

	entries := []models.AccountingEntry{
		{
			BizType:     "refund",
			BizID:       refund.ID,
			AccountType: "sales_refund",
			Direction:   models.AccountingDirectionDebit,
			Amount:      refund.Amount,
			Currency:    "CNY",
		},
		{
			BizType:     "refund",
			BizID:       refund.ID,
			AccountType: "cash",
			Direction:   models.AccountingDirectionCredit,
			Amount:      refund.Amount,
			Currency:    "CNY",
		},
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entries).Error; err != nil {
		return err
	}
	return outbox.Publish(tx, "refund", refund.ID, "RefundSucceeded", map[string]interface{}{
		"refundId":    refund.ID,
		"afterSaleId": afterSale.ID,
		"orderId":     order.OrderID,
		"amount":      refund.Amount,
		"items":       eventItems,
	})
}

func (s Service) reject(tx *gorm.DB, orderID string) error {
	var afterSale models.AfterSaleOrder
	if err := tx.Where("order_id = ? AND status = ?", orderID, models.AfterSaleStatusApplying).First(&afterSale).Error; err == nil {
		afterSale.Status = models.AfterSaleStatusRejected
		if err := tx.Save(&afterSale).Error; err != nil {
			return err
		}
	} else if err != gorm.ErrRecordNotFound {
		return err
	}
	return outbox.Publish(tx, "aftersale", afterSale.ID, "AfterSaleRejected", map[string]interface{}{
		"afterSaleId": afterSale.ID,
		"orderId":     orderID,
	})
}

func remainingOrderRefundAmount(tx *gorm.DB, order orderRefundSource) int {
	totalRefunded := sumRefundedAmount(tx, order.OrderID)
	remain := order.TotalAmount - totalRefunded
	if remain < 0 {
		return 0
	}
	return remain
}

func sumRefundedAmount(tx *gorm.DB, orderID string) int {
	var total int64
	_ = tx.Model(&models.RefundOrder{}).
		Where("order_id = ? AND status = ?", orderID, models.RefundStatusSuccess).
		Select("COALESCE(SUM(amount), 0)").
		Scan(&total).Error
	return int(total)
}

func applyLocalRefundProgress(tx *gorm.DB, orderID string, items []orderRefundItem) error {
	type row struct {
		OrderItemID uint
		Quantity    int
		Amount      int
	}
	var rows []row
	if err := tx.Table("after_sale_items").
		Select("after_sale_items.order_item_id, COALESCE(SUM(after_sale_items.quantity), 0) AS quantity, COALESCE(SUM(after_sale_items.approved_amount), 0) AS amount").
		Joins("JOIN after_sale_orders ON after_sale_orders.id = after_sale_items.after_sale_id").
		Where("after_sale_orders.order_id = ? AND after_sale_orders.status = ?", orderID, models.AfterSaleStatusRefunded).
		Group("after_sale_items.order_item_id").
		Scan(&rows).Error; err != nil {
		return err
	}
	byItem := make(map[uint]row, len(rows))
	for _, r := range rows {
		byItem[r.OrderItemID] = r
	}
	for i := range items {
		local := byItem[items[i].OrderItemID]
		if local.Amount > items[i].RefundedAmount {
			items[i].RefundedAmount = local.Amount
		}
		items[i].RefundableAmount = items[i].PayableAmount - items[i].RefundedAmount
		if items[i].RefundableAmount < 0 {
			items[i].RefundableAmount = 0
		}
		remainingQty := items[i].Quantity - local.Quantity
		if remainingQty < 0 {
			remainingQty = 0
		}
		if remainingQty < items[i].RefundableQty {
			items[i].RefundableQty = remainingQty
		}
	}
	return nil
}

func findApplyingAfterSale(tx *gorm.DB, userID uint, orderID string) (models.AfterSaleOrder, error) {
	var afterSale models.AfterSaleOrder
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_id = ? AND user_id = ? AND status = ?", orderID, userID, models.AfterSaleStatusApplying).
		First(&afterSale).Error
	if err == gorm.ErrRecordNotFound {
		return models.AfterSaleOrder{}, nil
	}
	return afterSale, err
}

func refundableQuantity(item models.OrderItem) int {
	if item.Quantity <= 0 || item.PayableAmount <= 0 {
		return 0
	}
	remaining := item.PayableAmount - item.RefundedAmount
	if remaining <= 0 {
		return 0
	}
	qty := remaining * item.Quantity / item.PayableAmount
	if qty <= 0 {
		return 1
	}
	if qty > item.Quantity {
		return item.Quantity
	}
	return qty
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

func loadOrderRefundSource(tx *gorm.DB, userID uint, orderID string) (orderRefundSource, error) {
	ctx, cancel, conn, err := core.GetGRPCConn("order", tx)
	if err != nil {
		return orderRefundSource{}, err
	}
	defer cancel()
	client := orderpb.NewOrderInternalServiceClient(conn)
	resp, err := client.GetRefundSource(ctx, &orderpb.GetRefundSourceRequest{
		UserId:  uint64(userID),
		OrderId: orderID,
	})
	if err != nil {
		return orderRefundSource{}, err
	}
	if resp == nil {
		return orderRefundSource{}, fmt.Errorf("refund source empty")
	}
	items := make([]orderRefundItem, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		items = append(items, orderRefundItem{
			OrderItemID:      uint(item.GetOrderItemId()),
			SkuID:            uint(item.GetSkuId()),
			Quantity:         int(item.GetQuantity()),
			PayableAmount:    int(item.GetPayableAmount()),
			RefundedAmount:   int(item.GetRefundedAmount()),
			RefundableQty:    int(item.GetRefundableQuantity()),
			RefundableAmount: int(item.GetRefundableAmount()),
		})
	}
	return orderRefundSource{
		OrderID:         resp.GetOrderId(),
		UserID:          uint(resp.GetUserId()),
		TotalAmount:     int(resp.GetTotalAmount()),
		Status:          int(resp.GetStatus()),
		PayStatus:       int(resp.GetPayStatus()),
		AfterSaleStatus: int(resp.GetAfterSaleStatus()),
		Items:           items,
	}, nil
}
