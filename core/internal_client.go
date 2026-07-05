package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"GoShop/models"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// InternalToken 内部安全鉴权 Token，防止外网恶意请求内部 API
var InternalToken = "goshop_internal_communication_secret_token"

// CallInternalService 对指定的内部微服务发起同步 HTTP 通信
// 具备自愈降级机制：如果目标网络未就绪（如单体运行/单测未启动其它进程），将自动使用当前传入的 db 连接回退本地 DB 操作，100% 保证开发与测试畅通。
func CallInternalService(db *gorm.DB, targetPort int, method, path string, reqBody interface{}, respDest interface{}) error {
	if os.Getenv("GOSHOP_FORCE_INTERNAL_FALLBACK") == "1" {
		return fallbackLocal(db, targetPort, method, path, reqBody, respDest)
	}

	url := fmt.Sprintf("http://%s%s", internalHTTPAddr(targetPort), path)

	var req *http.Request
	var err error

	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return internalCallError("internal request marshal failed", method, path, targetPort, 0, err)
		}
		req, err = http.NewRequest(method, url, bytes.NewBuffer(raw))
	} else {
		req, err = http.NewRequest(method, url, nil)
	}
	if err != nil {
		return internalCallError("internal request build failed", method, path, targetPort, 0, err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", InternalToken)
	if requestID := requestIDFromDB(db); requestID != "" {
		req.Header.Set(RequestIDHeader, requestID)
	}

	// 设置 5 秒超时保护
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		// 网络不可达（Dial Refused等），自动触发单元测试与单体开发下的【自愈本地降级】
		if Logger != nil {
			Logger.Warn("Internal HTTP-RPC unavailable, using local fallback", zap.String("method", method), zap.String("path", path), zap.Int("targetPort", targetPort), zap.Error(err))
		}
		return fallbackLocal(db, targetPort, method, path, reqBody, respDest)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var errData map[string]interface{}
		_ = json.NewDecoder(resp.Body).Decode(&errData)
		if errData != nil && errData["error"] != nil {
			return fmt.Errorf("internal call failed: method=%s path=%s targetPort=%d status=%d error=%v", method, path, targetPort, resp.StatusCode, errData["error"])
		}
		return fmt.Errorf("internal service call failed: method=%s path=%s targetPort=%d status=%d", method, path, targetPort, resp.StatusCode)
	}

	if respDest != nil {
		if err := json.NewDecoder(resp.Body).Decode(respDest); err != nil {
			return internalCallError("internal response decode failed", method, path, targetPort, resp.StatusCode, err)
		}
	}

	return nil
}

func internalCallError(msg, method, path string, targetPort, status int, err error) error {
	return fmt.Errorf("%s: method=%s path=%s targetPort=%d status=%d: %w", msg, method, path, targetPort, status, err)
}

func internalHTTPAddr(targetPort int) string {
	if key := internalHTTPAddrEnv(targetPort); key != "" {
		if addr := os.Getenv(key); addr != "" {
			return addr
		}
	}
	return "127.0.0.1:" + strconv.Itoa(targetPort)
}

func internalHTTPAddrEnv(targetPort int) string {
	switch targetPort {
	case 8101:
		return "GOSHOP_USER_HTTP_ADDR"
	case 8102:
		return "GOSHOP_PRODUCT_HTTP_ADDR"
	case 8103:
		return "GOSHOP_INVENTORY_HTTP_ADDR"
	case 8104:
		return "GOSHOP_PROMOTION_HTTP_ADDR"
	case 8105:
		return "GOSHOP_ORDER_HTTP_ADDR"
	case 8106:
		return "GOSHOP_PAYMENT_HTTP_ADDR"
	case 8107:
		return "GOSHOP_AFTERSALE_HTTP_ADDR"
	case 8108:
		return "GOSHOP_CART_HTTP_ADDR"
	case 8109:
		return "GOSHOP_SCHEDULER_HTTP_ADDR"
	default:
		return ""
	}
}

func requestIDFromDB(db *gorm.DB) string {
	if db != nil && db.Statement != nil {
		if requestID := RequestIDFromContext(db.Statement.Context); requestID != "" {
			return requestID
		}
	}
	return CurrentRequestID()
}

// fallbackLocal 本地自愈降级处理器（用于开发期和单元测试期间直接读取数据库，完全摆脱对具体业务包导入的依赖以防循环引用）
func fallbackLocal(db *gorm.DB, targetPort int, method, path string, reqBody interface{}, respDest interface{}) error {
	if db == nil {
		db = DB // 如果没传，兜底用全局连接
	}
	if db == nil {
		return fmt.Errorf("local database connection not initialized")
	}

	// 1. 商品服务降级 (GET /api/internal/products/:id)
	if targetPort == 8102 && method == "GET" && strings.HasPrefix(path, "/api/internal/products/") && !strings.HasSuffix(path, "/cart-summary") {
		parts := strings.Split(path, "/")
		idStr := parts[len(parts)-1]
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return err
		}
		destSku, ok := respDest.(*models.Sku)
		if !ok {
			return fmt.Errorf("invalid dest type for product fallback")
		}
		return db.Preload("Spu").Where("id = ?", id).First(destSku).Error
	}

	if targetPort == 8102 && method == "GET" && strings.HasPrefix(path, "/api/internal/products/") && strings.HasSuffix(path, "/cart-summary") {
		parts := strings.Split(path, "/")
		if len(parts) < 2 {
			return fmt.Errorf("invalid product summary path")
		}
		idStr := parts[len(parts)-2]
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return err
		}

		var sku models.Sku
		if err := db.Where("id = ?", id).First(&sku).Error; err != nil {
			return err
		}

		var spu models.Spu
		if err := db.Where("id = ?", sku.SpuID).First(&spu).Error; err != nil {
			return err
		}
		var category models.Category
		_ = db.Select("name").First(&category, "id = ?", spu.CategoryID).Error

		summary := struct {
			SkuID        uint   `json:"skuId"`
			SpuID        uint   `json:"spuId"`
			SpuName      string `json:"spuName"`
			SkuName      string `json:"skuName"`
			CategoryName string `json:"categoryName"`
			Price        int    `json:"price"`
			Image        string `json:"image"`
		}{
			SkuID:        sku.ID,
			SpuID:        sku.SpuID,
			SpuName:      spu.Name,
			SkuName:      sku.Title,
			CategoryName: category.Name,
			Price:        sku.Price,
			Image:        spu.MainImage,
		}
		raw, err := json.Marshal(summary)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	if targetPort == 8105 && method == "GET" && strings.HasPrefix(path, "/api/internal/orders/") && strings.Contains(path, "/payment-source") {
		parsed, err := url.Parse("http://internal" + path)
		if err != nil {
			return err
		}
		parts := strings.Split(parsed.Path, "/")
		if len(parts) < 2 {
			return fmt.Errorf("invalid order payment source path")
		}
		orderID := parts[len(parts)-2]
		userID, _ := strconv.Atoi(parsed.Query().Get("userId"))

		query := db.Where("id = ?", orderID)
		if userID > 0 {
			query = query.Where("user_id = ?", uint(userID))
		}
		var order models.Order
		if err := query.First(&order).Error; err != nil {
			return err
		}
		source := struct {
			OrderID      string     `json:"orderId"`
			UserID       uint       `json:"userId"`
			TotalAmount  int        `json:"totalAmount"`
			Status       int        `json:"status"`
			PayStatus    int        `json:"payStatus"`
			UserCouponID uint       `json:"userCouponId"`
			PayExpireAt  *time.Time `json:"payExpireAt,omitempty"`
		}{
			OrderID:      order.ID,
			UserID:       order.UserID,
			TotalAmount:  order.TotalAmount,
			Status:       order.Status,
			PayStatus:    order.PayStatus,
			UserCouponID: order.UserCouponID,
			PayExpireAt:  order.PayExpireAt,
		}
		raw, err := json.Marshal(source)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	if targetPort == 8105 && method == "GET" && strings.HasPrefix(path, "/api/internal/orders/expired-pending") {
		parsed, err := url.Parse("http://internal" + path)
		if err != nil {
			return err
		}
		limit := 100
		if rawLimit := parsed.Query().Get("limit"); rawLimit != "" {
			if parsedLimit, err := strconv.Atoi(rawLimit); err == nil && parsedLimit > 0 {
				limit = parsedLimit
			}
		}
		var orders []models.Order
		if err := db.Select("id").
			Where("status = ? AND pay_expire_at IS NOT NULL AND pay_expire_at < ?", models.OrderStatusPendingPayment, time.Now()).
			Limit(limit).
			Find(&orders).Error; err != nil {
			return err
		}
		ids := make([]string, 0, len(orders))
		for _, order := range orders {
			ids = append(ids, order.ID)
		}
		raw, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	if targetPort == 8105 && method == "POST" && path == "/api/internal/orders/seckill-create" {
		var req struct {
			OrderID     string    `json:"orderId"`
			UserID      uint      `json:"userId"`
			SkuID       uint      `json:"skuId"`
			Price       int       `json:"price"`
			Quantity    int       `json:"quantity"`
			PayExpireAt time.Time `json:"payExpireAt"`
		}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &req); err != nil {
			return err
		}
		if req.OrderID == "" || req.UserID == 0 || req.SkuID == 0 || req.Price <= 0 || req.Quantity <= 0 {
			return fmt.Errorf("invalid seckill order request")
		}
		return db.Transaction(func(tx *gorm.DB) error {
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

	if targetPort == 8105 && method == "GET" && strings.HasPrefix(path, "/api/internal/orders/") && strings.Contains(path, "/review-eligibility") {
		parsed, err := url.Parse("http://internal" + path)
		if err != nil {
			return err
		}
		parts := strings.Split(parsed.Path, "/")
		orderID := parts[len(parts)-2]
		userID, _ := strconv.Atoi(parsed.Query().Get("userId"))
		skuID, _ := strconv.Atoi(parsed.Query().Get("skuId"))

		var count int64
		err = db.Model(&models.Order{}).
			Joins("JOIN order_items ON order_items.order_id = orders.id").
			Where("orders.id = ? AND orders.user_id = ? AND orders.status = ? AND order_items.sku_id = ?",
				orderID, userID, models.OrderStatusCompleted, skuID).
			Count(&count).Error
		if err != nil {
			return err
		}

		rawBytes, _ := json.Marshal(map[string]interface{}{"eligible": count > 0})
		return json.Unmarshal(rawBytes, respDest)
	}

	if targetPort == 8105 && method == "GET" && strings.HasPrefix(path, "/api/internal/orders/") && strings.Contains(path, "/refund-source") {
		parsed, err := url.Parse("http://internal" + path)
		if err != nil {
			return err
		}
		parts := strings.Split(parsed.Path, "/")
		orderID := parts[len(parts)-2]
		userID, _ := strconv.Atoi(parsed.Query().Get("userId"))

		query := db.Preload("Items").Where("id = ?", orderID)
		if userID > 0 {
			query = query.Where("user_id = ?", uint(userID))
		}
		var order models.Order
		if err := query.First(&order).Error; err != nil {
			return err
		}
		type refundItem struct {
			OrderItemID     uint `json:"orderItemId"`
			SkuID           uint `json:"skuId"`
			Quantity        int  `json:"quantity"`
			PayableAmount   int  `json:"payableAmount"`
			RefundedAmount  int  `json:"refundedAmount"`
			RefundableQty   int  `json:"refundableQuantity"`
			RefundableValue int  `json:"refundableAmount"`
		}
		items := make([]refundItem, 0, len(order.Items))
		for _, item := range order.Items {
			refundable := item.PayableAmount - item.RefundedAmount
			if refundable < 0 {
				refundable = 0
			}
			refundableQty := 0
			if item.Quantity > 0 && item.PayableAmount > 0 && refundable > 0 {
				refundableQty = refundable * item.Quantity / item.PayableAmount
				if refundableQty <= 0 {
					refundableQty = 1
				}
			}
			items = append(items, refundItem{
				OrderItemID:     item.ID,
				SkuID:           item.SkuID,
				Quantity:        item.Quantity,
				PayableAmount:   item.PayableAmount,
				RefundedAmount:  item.RefundedAmount,
				RefundableQty:   refundableQty,
				RefundableValue: refundable,
			})
		}
		source := struct {
			OrderID         string       `json:"orderId"`
			UserID          uint         `json:"userId"`
			TotalAmount     int          `json:"totalAmount"`
			Status          int          `json:"status"`
			PayStatus       int          `json:"payStatus"`
			AfterSaleStatus int          `json:"afterSaleStatus"`
			Items           []refundItem `json:"items"`
		}{
			OrderID:         order.ID,
			UserID:          order.UserID,
			TotalAmount:     order.TotalAmount,
			Status:          order.Status,
			PayStatus:       order.PayStatus,
			AfterSaleStatus: order.AfterSaleStatus,
			Items:           items,
		}
		raw, err := json.Marshal(source)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	if targetPort == 8105 && method == "POST" && strings.HasPrefix(path, "/api/internal/orders/") && strings.Contains(path, "/refund-apply") {
		parts := strings.Split(path, "/")
		orderID := parts[len(parts)-2]
		var reqMap map[string]interface{}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &reqMap); err != nil {
			return err
		}
		userID := uint(reqMap["userId"].(float64))
		reason, _ := reqMap["reason"].(string)
		proof, _ := reqMap["proof"].(string)
		return db.Transaction(func(tx *gorm.DB) error {
			var order models.Order
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ? AND user_id = ?", orderID, userID).Error; err != nil {
				return err
			}
			if order.Status == models.OrderStatusRefundApplying || order.AfterSaleStatus == models.AfterSaleStatusApplying {
				return nil
			}
			if (order.Status != models.OrderStatusPaid && order.Status != models.OrderStatusShipped && order.Status != models.OrderStatusCompleted) || (order.PayStatus != models.PayStatusPaid && order.PayStatus != models.PayStatusPartialRefunded) {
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
			return tx.Create(&models.OrderStateLog{
				OrderID:      order.ID,
				FromStatus:   fromStatus,
				ToStatus:     models.OrderStatusRefundApplying,
				OperatorType: 1,
				OperatorID:   userID,
				Event:        "AFTERSALE_APPLIED",
				Remark:       reason,
			}).Error
		})
	}

	if targetPort == 8105 && method == "POST" && strings.HasPrefix(path, "/api/internal/orders/") && strings.Contains(path, "/cancel-pending") {
		parts := strings.Split(path, "/")
		orderID := parts[len(parts)-2]
		var req struct {
			Reason string `json:"reason"`
		}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		_ = json.Unmarshal(rawBytes, &req)
		if req.Reason == "" {
			req.Reason = "支付超时自动取消并释放库存"
		}

		var before models.Order
		if err := db.Select("id", "status").First(&before, "id = ?", orderID).Error; err != nil {
			return err
		}
		err = db.Transaction(func(tx *gorm.DB) error {
			var order models.Order
			if err := tx.First(&order, "id = ?", orderID).Error; err != nil {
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
			if order.UserCouponID > 0 && tx.Migrator().HasTable(&models.UserCoupon{}) {
				now := time.Now()
				if err := tx.Model(&models.UserCoupon{}).
					Where("id = ? AND status = ? AND locked_order_id = ?", order.UserCouponID, models.UserCouponStatusLocked, order.ID).
					Updates(map[string]interface{}{
						"status":          models.UserCouponStatusAvailable,
						"locked_order_id": "",
						"locked_at":       nil,
						"updated_at":      now,
					}).Error; err != nil {
					return err
				}
			}
			if tx.Migrator().HasTable(&models.InventoryReservation{}) {
				var reservations []models.InventoryReservation
				if err := tx.Where("order_id = ? AND status = ?", order.ID, models.ReservationStatusReserved).Find(&reservations).Error; err != nil {
					return err
				}
				for _, reservation := range reservations {
					var inv models.SkuInventory
					if err := tx.Where("sku_id = ?", reservation.SkuID).First(&inv).Error; err != nil {
						return err
					}
					if inv.Reserved < reservation.Quantity {
						return fmt.Errorf("SKU %d 预占库存不足，无法释放", reservation.SkuID)
					}
					inv.Reserved -= reservation.Quantity
					inv.Available += reservation.Quantity
					inv.Version++
					if err := tx.Save(&inv).Error; err != nil {
						return err
					}
					if err := tx.Model(&reservation).Updates(map[string]interface{}{
						"status":     models.ReservationStatusReleased,
						"updated_at": time.Now(),
					}).Error; err != nil {
						return err
					}
					if tx.Migrator().HasTable(&models.InventoryJournal{}) {
						if err := tx.Create(&models.InventoryJournal{
							SkuID:         reservation.SkuID,
							OrderID:       order.ID,
							ReservationID: reservation.ID,
							ChangeType:    "RELEASE",
							Quantity:      reservation.Quantity,
						}).Error; err != nil {
							return err
						}
					}
				}
			}
			if err := tx.Create(&models.OrderStateLog{
				OrderID:      order.ID,
				FromStatus:   fromStatus,
				ToStatus:     models.OrderStatusCanceled,
				OperatorType: 1,
				OperatorID:   order.UserID,
				Event:        "ORDER_TIMEOUT_CANCELED",
				Remark:       req.Reason,
			}).Error; err != nil {
				return err
			}
			if tx.Migrator().HasTable(&models.OutboxEvent{}) {
				rawPayload, _ := json.Marshal(map[string]interface{}{
					"orderId": order.ID,
					"userId":  order.UserID,
					"reason":  req.Reason,
				})
				now := time.Now()
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.OutboxEvent{
					EventID:       "OrderCanceled:" + order.ID,
					AggregateType: "order",
					AggregateID:   order.ID,
					EventType:     "OrderCanceled",
					Payload:       string(rawPayload),
					Status:        models.OutboxStatusPending,
					NextRetryAt:   now,
				}).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		var after models.Order
		if err := db.Select("id", "status").First(&after, "id = ?", orderID).Error; err != nil {
			return err
		}
		resp := struct {
			OrderID  string `json:"orderId"`
			Status   int    `json:"status"`
			Canceled bool   `json:"canceled"`
		}{
			OrderID:  orderID,
			Status:   after.Status,
			Canceled: before.Status == models.OrderStatusPendingPayment && after.Status == models.OrderStatusCanceled,
		}
		raw, err := json.Marshal(resp)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	if targetPort == 8105 && method == "POST" && strings.HasPrefix(path, "/api/internal/orders/") && strings.Contains(path, "/refund-complete") {
		parts := strings.Split(path, "/")
		orderID := parts[len(parts)-2]
		var req struct {
			Items []struct {
				OrderItemID uint `json:"orderItemId"`
				Amount      int  `json:"amount"`
			} `json:"items"`
			Remark string `json:"remark"`
		}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &req); err != nil {
			return err
		}
		return db.Transaction(func(tx *gorm.DB) error {
			var order models.Order
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, "id = ?", orderID).Error; err != nil {
				return err
			}
			if order.AfterSaleStatus == models.AfterSaleStatusRefunded && (order.PayStatus == models.PayStatusRefunded || order.PayStatus == models.PayStatusPartialRefunded) {
				return nil
			}
			for _, item := range req.Items {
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
			if err := tx.Model(&models.OrderItem{}).Where("order_id = ?", orderID).Select("COALESCE(SUM(refunded_amount), 0)").Scan(&totalRefunded).Error; err != nil {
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
			return tx.Create(&models.OrderStateLog{
				OrderID:      order.ID,
				FromStatus:   fromStatus,
				ToStatus:     order.Status,
				OperatorType: 1,
				OperatorID:   0,
				Event:        "AFTERSALE_APPROVED",
				Remark:       req.Remark,
			}).Error
		})
	}

	if targetPort == 8105 && method == "POST" && strings.HasPrefix(path, "/api/internal/orders/") && strings.Contains(path, "/refund-reject") {
		parts := strings.Split(path, "/")
		orderID := parts[len(parts)-2]
		return db.Transaction(func(tx *gorm.DB) error {
			var order models.Order
			if err := tx.First(&order, "id = ?", orderID).Error; err != nil {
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
			return tx.Create(&models.OrderStateLog{
				OrderID:      order.ID,
				FromStatus:   fromStatus,
				ToStatus:     models.OrderStatusRefundRejected,
				OperatorType: 1,
				OperatorID:   0,
				Event:        "AFTERSALE_REJECTED",
				Remark:       "商家拒绝退款申请",
			}).Error
		})
	}

	if targetPort == 8101 && method == "GET" && strings.HasPrefix(path, "/api/internal/addresses/") && strings.Contains(path, "/snapshot") {
		parsed, err := url.Parse("http://internal" + path)
		if err != nil {
			return err
		}
		parts := strings.Split(parsed.Path, "/")
		addressID, err := strconv.Atoi(parts[len(parts)-2])
		if err != nil {
			return err
		}
		userID, _ := strconv.Atoi(parsed.Query().Get("userId"))

		query := db.Where("id = ?", uint(addressID))
		if userID > 0 {
			query = query.Where("user_id = ?", uint(userID))
		}
		var address models.Address
		if err := query.First(&address).Error; err != nil {
			return err
		}
		snapshot := struct {
			ID            uint   `json:"id"`
			UserID        uint   `json:"userId"`
			ReceiverName  string `json:"receiverName"`
			ReceiverPhone string `json:"receiverPhone"`
			Province      string `json:"province"`
			City          string `json:"city"`
			District      string `json:"district"`
			DetailAddress string `json:"detailAddress"`
			FullAddress   string `json:"fullAddress"`
		}{
			ID:            address.ID,
			UserID:        address.UserID,
			ReceiverName:  string(address.ReceiverName),
			ReceiverPhone: string(address.ReceiverPhone),
			Province:      address.Province,
			City:          address.City,
			District:      address.District,
			DetailAddress: string(address.DetailAddress),
			FullAddress:   fmt.Sprintf("%s%s%s%s", address.Province, address.City, address.District, address.DetailAddress),
		}
		raw, err := json.Marshal(snapshot)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	// 2. 优惠券 Candidates 降级 (POST /api/internal/promotion/candidates)
	if targetPort == 8104 && path == "/api/internal/promotion/candidates" {
		var reqMap map[string]interface{}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &reqMap); err != nil {
			return err
		}

		userIDFloat, ok1 := reqMap["userId"].(float64)
		selectedUCIDFloat, ok2 := reqMap["selectedUserCouponId"].(float64)
		subtotalFloat, ok3 := reqMap["subtotal"].(float64)
		if !ok1 || !ok2 || !ok3 {
			return fmt.Errorf("invalid numeric args in promotion candidates fallback")
		}

		userID := uint(userIDFloat)
		selectedUCID := uint(selectedUCIDFloat)
		subtotal := int(subtotalFloat)

		// 内存中直接模拟优惠券筛选以防依赖 promotion 包
		var userCoupons []models.UserCoupon
		now := time.Now()
		err = db.Preload("Coupon").
			Joins("JOIN coupons ON coupons.id = user_coupons.coupon_id").
			Where("user_coupons.user_id = ? AND user_coupons.status = ?", userID, models.UserCouponStatusAvailable).
			Where("coupons.end_time >= ?", now).
			Find(&userCoupons).Error
		if err != nil {
			return err
		}

		type LocalCandidate struct {
			UserCouponID   uint   `json:"userCouponId"`
			Available      bool   `json:"available"`
			Reason         string `json:"reason"`
			DiscountAmount int    `json:"discountAmount"`
		}
		var candidates []LocalCandidate
		for _, uc := range userCoupons {
			available := true
			reason := ""
			discount := 0
			if uc.Coupon.MinAmount > subtotal {
				available = false
				reason = "未达到优惠券使用门槛"
			} else {
				discount = uc.Coupon.Value
			}
			candidates = append(candidates, LocalCandidate{
				UserCouponID:   uc.ID,
				Available:      available,
				Reason:         reason,
				DiscountAmount: discount,
			})
		}

		if selectedUCID > 0 {
			var found bool
			for _, c := range candidates {
				if c.UserCouponID == selectedUCID {
					found = true
					break
				}
			}
			if !found {
				var selected models.UserCoupon
				if err := db.Preload("Coupon").First(&selected, "id = ? AND user_id = ?", selectedUCID, userID).Error; err == nil {
					available := true
					reason := ""
					discount := 0
					if selected.Coupon.MinAmount > subtotal {
						available = false
						reason = "未达到优惠券使用门槛"
					} else {
						discount = selected.Coupon.Value
					}
					candidates = append(candidates, LocalCandidate{
						UserCouponID:   selected.ID,
						Available:      available,
						Reason:         reason,
						DiscountAmount: discount,
					})
				}
			}
		}

		// 使用 JSON 反序列化写入 respDest 以排除直接强类型依赖
		raw, err := json.Marshal(candidates)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	// 3. 优惠券锁定降级 (POST /api/internal/promotion/lock)
	if targetPort == 8104 && path == "/api/internal/promotion/lock" {
		var reqMap map[string]interface{}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &reqMap); err != nil {
			return err
		}

		userID := uint(reqMap["userId"].(float64))
		userCouponID := uint(reqMap["userCouponId"].(float64))
		orderID := reqMap["orderId"].(string)
		subtotal := int(reqMap["subtotal"].(float64))

		var discount int
		err = db.Transaction(func(tx *gorm.DB) error {
			var uc models.UserCoupon
			if err := tx.Preload("Coupon").Where("id = ? AND user_id = ?", userCouponID, userID).First(&uc).Error; err != nil {
				return err
			}
			if uc.Status == models.UserCouponStatusLocked && uc.LockedOrderID == orderID {
				discount = uc.Coupon.Value
				return nil
			}
			if uc.Status != models.UserCouponStatusAvailable {
				return fmt.Errorf("优惠券不可用或已失效")
			}
			if uc.Coupon.MinAmount > subtotal {
				return fmt.Errorf("优惠券不可用或已失效")
			}

			now := time.Now()
			if !uc.Coupon.EndTime.IsZero() && uc.Coupon.EndTime.Before(now) {
				return fmt.Errorf("优惠券不可用或已失效")
			}
			if !uc.Coupon.StartTime.IsZero() && uc.Coupon.StartTime.After(now) {
				return fmt.Errorf("优惠券不可用或已失效")
			}

			discount = uc.Coupon.Value
			uc.Status = models.UserCouponStatusLocked
			uc.LockedOrderID = orderID
			return tx.Save(&uc).Error
		})
		if err != nil {
			return err
		}

		type LockResp struct {
			DiscountAmount int `json:"discountAmount"`
		}
		raw, err := json.Marshal(LockResp{DiscountAmount: discount})
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	// 4. 优惠券释放降级 (POST /api/internal/promotion/release)
	if targetPort == 8104 && path == "/api/internal/promotion/release" {
		var reqMap map[string]interface{}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &reqMap); err != nil {
			return err
		}

		userCouponID := uint(reqMap["userCouponId"].(float64))
		orderID := reqMap["orderId"].(string)

		return db.Transaction(func(tx *gorm.DB) error {
			var uc models.UserCoupon
			if err := tx.Where("id = ? AND locked_order_id = ?", userCouponID, orderID).First(&uc).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return nil // 幂等
				}
				return err
			}
			uc.Status = models.UserCouponStatusAvailable
			uc.LockedOrderID = ""
			return tx.Save(&uc).Error
		})
	}

	// 5. 库存预占锁定降级 (POST /api/internal/inventory/reserve)
	if targetPort == 8103 && path == "/api/internal/inventory/reserve" {
		var reqMap map[string]interface{}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &reqMap); err != nil {
			return err
		}

		orderID := reqMap["orderId"].(string)
		userID := uint(reqMap["userId"].(float64))
		rawItems := reqMap["items"].([]interface{})

		return db.Transaction(func(tx *gorm.DB) error {
			for _, it := range rawItems {
				itemMap := it.(map[string]interface{})
				skuID := uint(itemMap["skuId"].(float64))
				qty := int(itemMap["qty"].(float64))

				var inv models.SkuInventory
				err := tx.Where("sku_id = ?", skuID).First(&inv).Error
				if err != nil {
					if err == gorm.ErrRecordNotFound {
						var sku models.Sku
						if err := tx.Where("id = ?", skuID).First(&sku).Error; err != nil {
							return fmt.Errorf("SKU %d 不存在", skuID)
						}
						inv = models.SkuInventory{SkuID: sku.ID, Available: sku.Stock}
						if err := tx.Create(&inv).Error; err != nil {
							return err
						}
					} else {
						return err
					}
				}

				if inv.Available < qty {
					return fmt.Errorf("SKU %d 库存不足，仅剩 %d 件", skuID, inv.Available)
				}
				inv.Available -= qty
				inv.Reserved += qty
				inv.Version++
				if err := tx.Save(&inv).Error; err != nil {
					return err
				}

				res := models.InventoryReservation{
					ID:       fmt.Sprintf("RES-%s-%d", orderID, skuID),
					OrderID:  orderID,
					UserID:   userID,
					SkuID:    skuID,
					Quantity: qty,
					Status:   models.ReservationStatusReserved,
					ExpireAt: time.Now().Add(30 * time.Minute),
				}
				if err := tx.Create(&res).Error; err != nil {
					return err
				}
			}
			return nil
		})
	}

	// 6. 库存预占释放降级 (POST /api/internal/inventory/release)
	if targetPort == 8103 && path == "/api/internal/inventory/release" {
		var reqMap map[string]interface{}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &reqMap); err != nil {
			return err
		}

		orderID := reqMap["orderId"].(string)

		return db.Transaction(func(tx *gorm.DB) error {
			var reservations []models.InventoryReservation
			if err := tx.Where("order_id = ? AND status = ?", orderID, models.ReservationStatusReserved).Find(&reservations).Error; err != nil {
				return err
			}
			for _, res := range reservations {
				res.Status = models.ReservationStatusReleased
				if err := tx.Save(&res).Error; err != nil {
					return err
				}

				var inv models.SkuInventory
				if err := tx.Where("sku_id = ?", res.SkuID).First(&inv).Error; err != nil {
					return err
				}
				inv.Available += res.Quantity
				inv.Reserved -= res.Quantity
				inv.Version++
				if err := tx.Save(&inv).Error; err != nil {
					return err
				}
			}
			return nil
		})
	}

	if targetPort == 8103 && path == "/api/internal/inventory/restock" {
		var req struct {
			OrderID     string `json:"orderId"`
			RefundID    string `json:"refundId"`
			AfterSaleID string `json:"afterSaleId"`
			Items       []struct {
				SkuID    uint `json:"skuId"`
				Quantity int  `json:"quantity"`
			} `json:"items"`
		}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &req); err != nil {
			return err
		}
		sourceID, err := inventoryRestockSourceID(req.RefundID, req.AfterSaleID)
		if err != nil {
			return err
		}
		return db.Transaction(func(tx *gorm.DB) error {
			for _, item := range req.Items {
				if item.Quantity <= 0 {
					return fmt.Errorf("退款回补数量必须大于 0")
				}
				credential := models.InventoryRestockCredential{
					ID:       fmt.Sprintf("RSTOCK-%s-%d", sourceID, item.SkuID),
					SourceID: sourceID,
					OrderID:  req.OrderID,
					SkuID:    item.SkuID,
					Quantity: item.Quantity,
				}
				result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&credential)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					var existing models.InventoryRestockCredential
					if err := tx.First(&existing, "id = ?", credential.ID).Error; err != nil {
						return err
					}
					if existing.OrderID != req.OrderID || existing.Quantity != item.Quantity {
						return fmt.Errorf("退款回补幂等键冲突")
					}
					continue
				}
				var inv models.SkuInventory
				if err := tx.First(&inv, "sku_id = ?", item.SkuID).Error; err != nil {
					return err
				}
				if inv.Sold < item.Quantity {
					return fmt.Errorf("SKU %d 已售库存不足，无法退款回补", item.SkuID)
				}
				inv.Sold -= item.Quantity
				inv.Available += item.Quantity
				inv.Version++
				if err := tx.Save(&inv).Error; err != nil {
					return err
				}
				if err := tx.Create(&models.InventoryJournal{
					SkuID:         item.SkuID,
					OrderID:       req.OrderID,
					ReservationID: credential.ID,
					ChangeType:    "REFUND_RESTOCK",
					Quantity:      item.Quantity,
				}).Error; err != nil {
					return err
				}
			}
			return nil
		})
	}

	if targetPort == 8103 && method == "GET" && strings.HasPrefix(path, "/api/internal/inventory/reservations/") {
		parts := strings.Split(path, "/")
		orderID := parts[len(parts)-1]
		var reservations []models.InventoryReservation
		if err := db.Where("order_id = ?", orderID).Order("created_at asc").Find(&reservations).Error; err != nil {
			return err
		}
		raw, err := json.Marshal(reservations)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	if targetPort == 8108 && method == "POST" && path == "/api/internal/cart/clear-items" {
		var req struct {
			UserID uint   `json:"userId"`
			SkuIDs []uint `json:"skuIds"`
		}
		rawBytes, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(rawBytes, &req); err != nil {
			return err
		}
		if req.UserID == 0 || len(req.SkuIDs) == 0 {
			return nil
		}
		return db.Where("user_id = ? AND sku_id IN ?", req.UserID, req.SkuIDs).Delete(&models.CartItem{}).Error
	}

	if targetPort == 8106 && method == "GET" && strings.HasPrefix(path, "/api/internal/payments/by-order/") {
		parts := strings.Split(path, "/")
		orderID := parts[len(parts)-1]
		var payment models.PaymentOrder
		if err := db.Where("order_id = ?", orderID).Order("created_at desc").First(&payment).Error; err != nil {
			return err
		}
		raw, err := json.Marshal(payment)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	if targetPort == 8107 && method == "GET" && strings.HasPrefix(path, "/api/internal/aftersales/by-order/") {
		parts := strings.Split(path, "/")
		orderID := parts[len(parts)-1]
		var result struct {
			AfterSales   []models.AfterSaleOrder `json:"afterSales"`
			RefundOrders []models.RefundOrder    `json:"refundOrders"`
		}
		if err := db.Preload("Items").Where("order_id = ?", orderID).Order("created_at desc").Find(&result.AfterSales).Error; err != nil {
			return err
		}
		if err := db.Where("order_id = ?", orderID).Order("created_at desc").Find(&result.RefundOrders).Error; err != nil {
			return err
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	if targetPort == 8107 && method == "GET" && path == "/api/internal/aftersales/pending-count" {
		var count int64
		if err := db.Model(&models.AfterSaleOrder{}).
			Where("status = ?", models.AfterSaleStatusApplying).
			Count(&count).Error; err != nil {
			return err
		}
		raw, err := json.Marshal(map[string]int64{"count": count})
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	if targetPort == 8107 && method == "GET" && path == "/api/internal/aftersales/all-refunds" {
		var refunds []models.RefundOrder
		if err := db.Find(&refunds).Error; err != nil {
			return err
		}
		raw, err := json.Marshal(refunds)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, respDest)
	}

	return fmt.Errorf("no connection to service at port %d, and fallback local not implemented for path %s", targetPort, path)
}

func inventoryRestockSourceID(refundID, afterSaleID string) (string, error) {
	if refundID != "" {
		return "refund:" + refundID, nil
	}
	if afterSaleID != "" {
		return "aftersale:" + afterSaleID, nil
	}
	return "", fmt.Errorf("退款回补缺少 refundId 或 afterSaleId")
}
