package handlers

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

type ReconRecord struct {
	Type           string    `json:"type"` // "payment" or "refund"
	ID             string    `json:"id"`
	OrderID        string    `json:"orderId"`
	Amount         int       `json:"amount"`
	Status         string    `json:"status"`
	ChannelTradeNo string    `json:"channelTradeNo"`
	CreatedAt      time.Time `json:"createdAt"`
}

// AdminGetReconciliationRecords 获取内部财务对账流水 (支持分页、日期范围与单号筛选)
// @Summary 获取内部财务对账流水
// @Tags admin
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/admin/finance/reconciliation [get]
func AdminGetReconciliationRecords(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}
	db := core.ReplicaDB
	if db == nil {
		db = core.DB
	}

	pageStr := c.DefaultQuery("page", "1")
	pageSizeStr := c.DefaultQuery("pageSize", "10")
	typeFilter := c.Query("type") // "payment" or "refund"
	orderIDFilter := c.Query("orderId")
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
	if pageSize > 100 {
		pageSize = 100
	}
	if typeFilter != "" && typeFilter != "payment" && typeFilter != "refund" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "type 仅支持 payment 或 refund"})
		return
	}

	var startDate, endDate time.Time
	if startDateStr != "" {
		parsed, err := time.Parse("2006-01-02", startDateStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "startDate 格式必须为 YYYY-MM-DD"})
			return
		}
		startDate = parsed
	}
	if endDateStr != "" {
		parsed, err := time.Parse("2006-01-02", endDateStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "endDate 格式必须为 YYYY-MM-DD"})
			return
		}
		endDate = parsed.AddDate(0, 0, 1) // Add 24h to include the entire end date
	}

	// 1. 查询支付单 (应用数据库层过滤以提高效率)
	var payments []models.PaymentOrder
	payQuery := db.Model(&models.PaymentOrder{})
	if startDateStr != "" {
		payQuery = payQuery.Where("created_at >= ?", startDate)
	}
	if endDateStr != "" {
		payQuery = payQuery.Where("created_at < ?", endDate)
	}
	if orderIDFilter != "" {
		payQuery = payQuery.Where("order_id LIKE ?", "%"+orderIDFilter+"%")
	}
	if err := payQuery.Find(&payments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "查询本地支付单失败: " + err.Error()})
		return
	}

	// 2. 跨微服务调取退款单
	var refunds []models.RefundOrder
	// Note: internal aftersales API usually returns all refunds. We will filter them in-memory or database fallback
	aftersalesErr := core.CallInternalService(core.DB, 8107, "GET", "/api/internal/aftersales/all-refunds", nil, &refunds)
	if aftersalesErr != nil {
		// Fallback to local DB query
		refQuery := db.Model(&models.RefundOrder{})
		if startDateStr != "" {
			refQuery = refQuery.Where("created_at >= ?", startDate)
		}
		if endDateStr != "" {
			refQuery = refQuery.Where("created_at < ?", endDate)
		}
		if orderIDFilter != "" {
			refQuery = refQuery.Where("order_id LIKE ?", "%"+orderIDFilter+"%")
		}
		if err := refQuery.Find(&refunds).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "查询本地退款单失败: " + err.Error()})
			return
		}
	} else {
		// If microservice call succeeded, filter refunds list in-memory based on criteria
		var filteredRefunds []models.RefundOrder
		for _, r := range refunds {
			if startDateStr != "" && r.CreatedAt.Before(startDate) {
				continue
			}
			if endDateStr != "" && !r.CreatedAt.Before(endDate) {
				continue
			}
			if orderIDFilter != "" && !strings.Contains(strings.ToLower(r.OrderID), strings.ToLower(orderIDFilter)) {
				continue
			}
			filteredRefunds = append(filteredRefunds, r)
		}
		refunds = filteredRefunds
	}

	// 3. 合并与统计 (只统计符合筛选条件的数据)
	var records []ReconRecord
	var totalPayments int64 = 0
	var totalRefunds int64 = 0

	// Apply payment records if no typeFilter or typeFilter is "payment"
	if typeFilter == "" || typeFilter == "payment" {
		for _, p := range payments {
			if p.Status == models.PaymentStatusPaid {
				totalPayments += int64(p.Amount)
			}
			statusStr := "created"
			if p.Status == models.PaymentStatusPaid {
				statusStr = "paid"
			} else if p.Status == models.PaymentStatusFailed {
				statusStr = "failed"
			}
			records = append(records, ReconRecord{
				Type:           "payment",
				ID:             string(p.ID),
				OrderID:        p.OrderID,
				Amount:         p.Amount,
				Status:         statusStr,
				ChannelTradeNo: p.ChannelTradeNo,
				CreatedAt:      p.CreatedAt,
			})
		}
	}

	// Apply refund records if no typeFilter or typeFilter is "refund"
	if typeFilter == "" || typeFilter == "refund" {
		for _, r := range refunds {
			if r.Status == models.RefundStatusSuccess {
				totalRefunds += int64(r.Amount)
			}
			statusStr := "created"
			if r.Status == models.RefundStatusSuccess {
				statusStr = "success"
			}
			records = append(records, ReconRecord{
				Type:           "refund",
				ID:             r.ID,
				OrderID:        r.OrderID,
				Amount:         r.Amount,
				Status:         statusStr,
				ChannelTradeNo: r.ChannelRefundNo,
				CreatedAt:      r.CreatedAt,
			})
		}
	}

	// 4. 按时间降序排列
	sort.Slice(records, func(i, j int) bool {
		return records[i].CreatedAt.After(records[j].CreatedAt)
	})

	// 5. 分页截取
	total := len(records)
	offset := (page - 1) * pageSize
	if offset < 0 {
		offset = 0
	}
	var paginatedRecords []ReconRecord
	if offset < total {
		end := offset + pageSize
		if end > total {
			end = total
		}
		paginatedRecords = records[offset:end]
	} else {
		paginatedRecords = []ReconRecord{}
	}

	c.JSON(http.StatusOK, gin.H{
		"total":         total,
		"page":          page,
		"pageSize":      pageSize,
		"records":       paginatedRecords,
		"totalPayments": totalPayments,
		"totalRefunds":  totalRefunds,
		"netRevenue":    totalPayments - totalRefunds,
	})
}
