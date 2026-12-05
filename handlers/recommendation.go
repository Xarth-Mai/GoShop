package handlers

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"GoShop/core"
	"GoShop/internal/recommendation"

	"github.com/gin-gonic/gin"
)

type RecommendationRequest struct {
	Query     string `json:"query" binding:"required"`
	MaxBudget int    `json:"maxBudget"` // CNY cents, zero means unlimited.
}

// RecommendProducts uses only current, published catalog entries.
// @Summary AI 商品推荐
// @Tags product
// @Accept json
// @Produce json
// @Param body body RecommendationRequest true "需求和预算（分）"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 503 {object} map[string]interface{}
// @Router /api/products/recommendations [post]
func RecommendProducts(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var req RecommendationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请输入有效的购物需求"})
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" || utf8.RuneCountInString(req.Query) > 500 || req.MaxBudget < 0 || req.MaxBudget > 100000000 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "购物需求限 500 字，预算范围 0 至 100 万元"})
		return
	}
	client := recommendation.FromEnv()
	if !client.Configured() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "AI 购物助手尚未配置"})
		return
	}
	if core.ReplicaDB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "商品数据库未就绪"})
		return
	}

	query := core.ReplicaDB.WithContext(c.Request.Context()).Table("spus").
		Select("spus.id, spus.name, spus.subtitle, MIN(skus.price) AS price").
		Joins("JOIN skus ON skus.spu_id = spus.id").
		Where("spus.status = ? AND skus.price > 0", 1)
	if req.MaxBudget > 0 {
		query = query.Where("skus.price <= ?", req.MaxBudget)
	}
	var catalog []recommendation.Product
	if err := query.Group("spus.id, spus.name, spus.subtitle").Order("spus.id").
		Limit(recommendation.MaxCandidates).Scan(&catalog).Error; err != nil {
		internalError(c, "AI 商品目录查询失败", "读取商品目录失败，请稍后重试", err)
		return
	}

	result, err := client.Recommend(c.Request.Context(), req.Query, catalog)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"message": "AI 推荐暂时不可用，请稍后重试"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"recommendations": result, "candidateCount": len(catalog)})
}
