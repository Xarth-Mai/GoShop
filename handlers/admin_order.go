package handlers

import (
	"net/http"
	"strconv"
	"time"

	"GoShop/core"
	"GoShop/internal/serviceclient"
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
		c.JSON(http.StatusInternalServerError, gin.H{"message": "获取订单列表失败: " + err.Error()})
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
		if sku, err := serviceclient.GetProductSku(core.DB, item.SkuID); err == nil {
			item.Sku = sku
		}
		enrichItems = append(enrichItems, item)
	}
	order.Items = enrichItems

	// Load state logs
	var stateLogs []models.OrderStateLog
	core.DB.Where("order_id = ?", orderID).Order("created_at asc").Find(&stateLogs)

	// Load payment order if any
	var paymentOrderPtr *models.PaymentOrder
	if paymentOrder, err := serviceclient.GetPaymentByOrder(core.DB, orderID); err == nil {
		paymentOrderPtr = &paymentOrder
	}

	// Load aftersale orders if any
	var afterSales []models.AfterSaleOrder
	var refundOrders []models.RefundOrder
	if afterSaleResult, err := serviceclient.GetAfterSalesByOrder(core.DB, orderID); err == nil {
		afterSales = afterSaleResult.AfterSales
		refundOrders = afterSaleResult.RefundOrders
	}

	c.JSON(http.StatusOK, gin.H{
		"order":        order,
		"stateLogs":    stateLogs,
		"paymentOrder": paymentOrderPtr,
		"afterSales":   afterSales,
		"refundOrders": refundOrders,
	})
}
