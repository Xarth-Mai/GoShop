package handlers

import (
	"net/http"
	"strconv"
	"time"

	"GoShop/api/gen/aftersalepb"
	"GoShop/api/gen/paymentpb"
	"GoShop/api/gen/productpb"
	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

// AdminGetOrders 后台分页查询全量订单
func AdminGetOrders(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	pageStr := c.DefaultQuery("page", "1")
	pageSizeStr := c.DefaultQuery("pageSize", "10")
	statusStr := c.Query("status")
	keyword := c.Query("keyword") // 可搜索订单ID或收货人姓名
	startDateStr := c.Query("startDate")
	endDateStr := c.Query("endDate")

	page, _ := strconv.Atoi(pageStr)
	pageSize, _ := strconv.Atoi(pageSizeStr)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}

	query := core.DB.Model(&models.Order{})

	if statusStr != "" {
		status, err := strconv.Atoi(statusStr)
		if err == nil {
			query = query.Where("status = ?", status)
		}
	}

	if keyword != "" {
		query = query.Where("id LIKE ? OR receiver_name LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}

	if startDateStr != "" {
		if startDate, err := time.Parse("2006-01-02", startDateStr); err == nil {
			query = query.Where("created_at >= ?", startDate)
		}
	}
	if endDateStr != "" {
		if endDate, err := time.Parse("2006-01-02", endDateStr); err == nil {
			// Add 24 hours to include the entire end date
			query = query.Where("created_at < ?", endDate.AddDate(0, 0, 1))
		}
	}

	var total int64
	query.Count(&total)

	var orders []models.Order
	offset := (page - 1) * pageSize
	if err := query.Preload("Items").Order("created_at desc").Offset(offset).Limit(pageSize).Find(&orders).Error; err != nil {
		internalError(c, "后台获取订单列表失败", "获取订单列表失败，请稍后重试", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
		"data":     orders,
	})
}

// AdminGetOrderDetail 后台获取订单详情
func AdminGetOrderDetail(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	orderID := c.Param("id")

	var order models.Order
	if err := core.DB.Preload("Items").First(&order, "id = ?", orderID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "订单不存在"})
		return
	}

	// Enrich items with SKU details
	var enrichItems []models.OrderItem
	for _, item := range order.Items {
		ctx, cancel, conn, err := core.GetGRPCConn("product", core.DB)
		if err == nil {
			client := productpb.NewProductInternalServiceClient(conn)
			if resp, err := client.GetSku(ctx, &productpb.GetSkuRequest{SkuId: uint64(item.SkuID)}); err == nil {
				item.Sku = core.SkuFromProto(resp)
			}
			cancel()
		}
		enrichItems = append(enrichItems, item)
	}
	order.Items = enrichItems

	// Load state logs
	var stateLogs []models.OrderStateLog
	core.DB.Where("order_id = ?", orderID).Order("created_at asc").Find(&stateLogs)

	// Load payment order if any
	var paymentOrderPtr *models.PaymentOrder
	ctxPay, cancelPay, connPay, errPay := core.GetGRPCConn("payment", core.DB)
	if errPay == nil {
		client := paymentpb.NewPaymentInternalServiceClient(connPay)
		if po, err := client.GetPaymentByOrder(ctxPay, &paymentpb.GetPaymentByOrderRequest{OrderId: orderID}); err == nil && po != nil {
			paymentOrder := core.PaymentOrderFromProto(po)
			paymentOrderPtr = &paymentOrder
		}
		cancelPay()
	}

	// Load aftersale orders if any
	var afterSales []models.AfterSaleOrder
	var refundOrders []models.RefundOrder
	ctxAfter, cancelAfter, connAfter, errAfter := core.GetGRPCConn("aftersale", core.DB)
	if errAfter == nil {
		client := aftersalepb.NewAfterSaleInternalServiceClient(connAfter)
		if resp, err := client.GetAfterSalesByOrder(ctxAfter, &aftersalepb.GetAfterSalesByOrderRequest{OrderId: orderID}); err == nil {
			for _, as := range resp.GetAfterSales() {
				afterSales = append(afterSales, core.AfterSaleOrderFromProto(as))
			}
			for _, r := range resp.GetRefundOrders() {
				refundOrders = append(refundOrders, core.RefundOrderFromProto(r))
			}
		}
		cancelAfter()
	}

	c.JSON(http.StatusOK, gin.H{
		"order":        order,
		"stateLogs":    stateLogs,
		"paymentOrder": paymentOrderPtr,
		"afterSales":   afterSales,
		"refundOrders": refundOrders,
	})
}
