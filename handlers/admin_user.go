package handlers

import (
	"net/http"
	"strconv"
	"strings"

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
	query := db.Model(&models.User{})
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("username LIKE ? OR email LIKE ? OR phone LIKE ?", like, like, like)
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
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "统计用户失败: " + err.Error()})
		return
	}

	var users []models.User
	offset := (page - 1) * pageSize
	if err := query.Order("id desc").Offset(offset).Limit(pageSize).Find(&users).Error; err != nil {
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

func AdminUpdateUserStatus(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的用户ID"})
		return
	}

	var req struct {
		Status int `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数解析失败: " + err.Error()})
		return
	}
	if req.Status != 1 && req.Status != 2 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "用户状态只能为 1 或 2"})
		return
	}

	var user models.User
	if err := core.DB.First(&user, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户未找到"})
		return
	}
	if err := core.DB.Model(&user).Update("status", req.Status).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新用户状态失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "用户状态已更新"})
}
