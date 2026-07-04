package handlers

import (
	"fmt"
	"net/http"
	"strconv"

	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

type CreateReviewRequest struct {
	OrderID string `json:"orderId" binding:"required"`
	SkuID   uint   `json:"skuId" binding:"required"`
	Rating  int    `json:"rating" binding:"required"`
	Comment string `json:"comment"`
	Images  string `json:"images"` // default "[]"
}

// CreateReview 创建商品评价
// @Summary 创建商品评价
// @Tags review
// @Accept json
// @Produce json
// @Param body body CreateReviewRequest true "评价参数"
// @Success 200 {object} map[string]interface{}
// @Router /api/reviews [post]
func CreateReview(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	userID := c.GetUint("userId")
	username := c.GetString("username")

	var req CreateReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数解析失败: " + err.Error()})
		return
	}

	if req.Rating < 1 || req.Rating > 5 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "评分必须在 1-5 之间"})
		return
	}

	// 1. 跨服务校验该订单是否属于该用户且已完成、包含该商品
	eligible, err := checkReviewEligibility(req.OrderID, userID, req.SkuID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "校验订单购买资格失败: " + err.Error()})
		return
	}
	if !eligible {
		c.JSON(http.StatusBadRequest, gin.H{"message": "您不具备评价此订单商品的资格，可能订单尚未完成或您未购买该商品"})
		return
	}

	// 2. 唯一性校验，防止重复评价
	var count int64
	var sku models.Sku
	if err := core.ReplicaDB.First(&sku, "id = ?", req.SkuID).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "规格未找到"})
		return
	}

	core.DB.Model(&models.ProductReview{}).
		Where("user_id = ? AND order_id = ? AND sku_id = ?", userID, req.OrderID, req.SkuID).
		Count(&count)

	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "您已评价过该商品，请勿重复提交"})
		return
	}

	if req.Images == "" {
		req.Images = "[]"
	}

	review := models.ProductReview{
		UserID:   userID,
		Username: username,
		SpuID:    sku.SpuID,
		SkuID:    req.SkuID,
		OrderID:  req.OrderID,
		Rating:   req.Rating,
		Comment:  req.Comment,
		Images:   req.Images,
		Status:   1, // 默认显示
	}

	if err := core.DB.Create(&review).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "创建评价失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": review})
}

func checkReviewEligibility(orderID string, userID, skuID uint) (bool, error) {
	var resp struct {
		Eligible bool `json:"eligible"`
	}
	err := core.CallInternalService(core.DB, 8105, "GET", fmt.Sprintf("/api/internal/orders/%s/review-eligibility?userId=%d&skuId=%d", orderID, userID, skuID), nil, &resp)
	if err != nil {
		return false, err
	}
	return resp.Eligible, nil
}

// GetProductReviews 公开获取商品评价列表
// @Summary 获取商品评价列表
// @Tags review
// @Produce json
// @Param id path int true "SPU ID"
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Success 200 {object} map[string]interface{}
// @Router /api/products/{id}/reviews [get]
func GetProductReviews(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	spuIDStr := c.Param("id")
	spuID, err := strconv.Atoi(spuIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的商品ID"})
		return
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

	var total int64
	core.ReplicaDB.Model(&models.ProductReview{}).Where("spu_id = ? AND status = 1", spuID).Count(&total)

	var reviews []models.ProductReview
	offset := (page - 1) * pageSize
	if err := core.ReplicaDB.Where("spu_id = ? AND status = 1", spuID).Order("created_at desc").Offset(offset).Limit(pageSize).Find(&reviews).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "获取评价失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
		"data":     reviews,
	})
}

// AdminGetReviews 后台获取全部商品评价
// @Summary 后台获取商品评价
// @Tags admin
// @Produce json
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Success 200 {object} map[string]interface{}
// @Router /api/admin/reviews [get]
func AdminGetReviews(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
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

	var total int64
	core.DB.Model(&models.ProductReview{}).Count(&total)

	var reviews []models.ProductReview
	offset := (page - 1) * pageSize
	if err := core.DB.Order("created_at desc").Offset(offset).Limit(pageSize).Find(&reviews).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "获取评价列表失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
		"data":     reviews,
	})
}

// AdminDeleteReview 后台评价管理 (软删除 status = 2)
// @Summary 后台屏蔽商品评价
// @Tags admin
// @Produce json
// @Param id path int true "评价 ID"
// @Success 200 {object} map[string]interface{}
// @Router /api/admin/reviews/{id} [delete]
func AdminDeleteReview(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的评价ID"})
		return
	}

	var review models.ProductReview
	if err := core.DB.First(&review, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "评价未找到"})
		return
	}

	// 软删除
	if err := core.DB.Model(&review).Update("status", 2).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "屏蔽评价失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "评价已屏蔽 (软删除)"})
}

func AdminUpdateReviewStatus(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的评价ID"})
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
		c.JSON(http.StatusBadRequest, gin.H{"message": "评价状态只能为 1 或 2"})
		return
	}

	var review models.ProductReview
	if err := core.DB.First(&review, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "评价未找到"})
		return
	}
	if err := core.DB.Model(&review).Update("status", req.Status).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "更新评价状态失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "评价状态已更新"})
}
