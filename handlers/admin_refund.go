package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

type adminRefundResponse struct {
	models.AfterSaleOrder
	Username string `json:"username,omitempty"`
	Email    string `json:"email,omitempty"`
}

func AdminGetRefunds(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}
	db := core.ReplicaDB
	if db == nil {
		db = core.DB
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}

	query := db.Model(&models.AfterSaleOrder{})
	switch strings.ToLower(strings.TrimSpace(c.DefaultQuery("status", "applying"))) {
	case "", "all":
	case "applying":
		query = query.Where("status = ?", models.AfterSaleStatusApplying)
	case "refunded":
		query = query.Where("status = ?", models.AfterSaleStatusRefunded)
	case "rejected":
		query = query.Where("status = ?", models.AfterSaleStatusRejected)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"message": "status 仅支持 applying/refunded/rejected/all"})
		return
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "统计退款单失败: " + err.Error()})
		return
	}

	var refunds []models.AfterSaleOrder
	if err := query.Preload("Items").Order("created_at desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&refunds).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "获取退款单失败: " + err.Error()})
		return
	}

	users := map[uint]models.User{}
	if db.Migrator().HasTable(&models.User{}) {
		for _, refund := range refunds {
			if _, ok := users[refund.UserID]; !ok {
				var user models.User
				if err := db.Select("id", "username", "email").First(&user, "id = ?", refund.UserID).Error; err == nil {
					users[refund.UserID] = user
				}
			}
		}
	}

	data := make([]adminRefundResponse, 0, len(refunds))
	for _, refund := range refunds {
		row := adminRefundResponse{AfterSaleOrder: refund}
		if user, ok := users[refund.UserID]; ok {
			row.Username = user.Username
			row.Email = user.Email
		}
		data = append(data, row)
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
		"data":     data,
	})
}
