package handlers

import (
	"net/http"
	"strconv"

	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

type AdminUserResponse struct {
	ID         uint   `json:"id"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	Role       string `json:"role"`
	Status     int    `json:"status"`
	CreatedAt  string `json:"createdAt"`
	OrderCount int64  `json:"orderCount"`
}

// AdminGetUsers 后台分页获取用户列表
func AdminGetUsers(c *gin.Context) {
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

	var total int64
	if err := db.Model(&models.User{}).Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "统计用户失败: " + err.Error()})
		return
	}

	var users []models.User
	offset := (page - 1) * pageSize
	if err := db.Order("id desc").Offset(offset).Limit(pageSize).Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "获取用户列表失败: " + err.Error()})
		return
	}

	var data []AdminUserResponse
	hasOrderTable := db.Migrator().HasTable(&models.Order{})
	for _, u := range users {
		var orderCount int64
		if hasOrderTable {
			if err := db.Model(&models.Order{}).Where("user_id = ?", u.ID).Count(&orderCount).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"message": "统计用户订单失败: " + err.Error()})
				return
			}
		}

		data = append(data, AdminUserResponse{
			ID:         u.ID,
			Username:   u.Username,
			Email:      u.Email,
			Role:       u.Role,
			Status:     u.Status,
			CreatedAt:  u.CreatedAt.Format("2006-01-02 15:04:05"),
			OrderCount: orderCount,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
		"data":     data,
	})
}
