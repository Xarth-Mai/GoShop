package handlers

import (
	"net/http"
	"sort"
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

// AdminGetReconciliationRecords 获取内部财务对账流水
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

	// 1. 本地查询所有支付单
	var payments []models.PaymentOrder
	if err := core.ReplicaDB.Find(&payments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "查询本地支付单失败: " + err.Error()})
		return
	}

	// 2. 跨微服务调取所有退款单 (售后服务 8107)
	var refunds []models.RefundOrder
	err := core.CallInternalService(core.DB, 8107, "GET", "/api/internal/aftersales/all-refunds", nil, &refunds)
	if err != nil {
		// Fallback to local DB query just in case of monolithic run where tables co-exist
		core.ReplicaDB.Find(&refunds)
	}

	// 3. 合并对账流水
	var records []ReconRecord
	var totalPayments int64 = 0
	var totalRefunds int64 = 0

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

	// 4. 按时间降序排列
	sort.Slice(records, func(i, j int) bool {
		return records[i].CreatedAt.After(records[j].CreatedAt)
	})

	c.JSON(http.StatusOK, gin.H{
		"records":       records,
		"totalPayments": totalPayments,
		"totalRefunds":  totalRefunds,
		"netRevenue":    totalPayments - totalRefunds,
	})
}
