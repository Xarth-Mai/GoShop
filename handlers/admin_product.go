package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AdminGetProducts 后台获取商品列表 (含 SKUs)
func AdminGetProducts(c *gin.Context) {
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
	core.DB.Model(&models.Spu{}).Count(&total)

	var products []models.Spu
	offset := (page - 1) * pageSize
	if err := core.DB.Preload("Skus").Order("id desc").Offset(offset).Limit(pageSize).Find(&products).Error; err != nil {
		internalError(c, "后台获取商品失败", "获取商品失败，请稍后重试", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
		"data":     products,
	})
}

// AdminCreateProduct 后台创建 SPU + SKUs
func AdminCreateProduct(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	var spu models.Spu
	if err := c.ShouldBindJSON(&spu); err != nil {
		badRequestError(c, "创建商品参数解析失败", "参数解析失败", err)
		return
	}
	if msg := validateAdminSpu(spu); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": msg})
		return
	}
	if len(spu.Skus) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "至少需要一个 SKU"})
		return
	}
	for _, sku := range spu.Skus {
		if msg := validateAdminSku(sku); msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"message": msg})
			return
		}
	}

	if err := core.DB.Transaction(func(tx *gorm.DB) error {
		return tx.Create(&spu).Error
	}); err != nil {
		internalError(c, "创建商品失败", "创建商品失败，请稍后重试", err)
		return
	}
	if err := syncSeckillProductStock(c.Request.Context(), spu.ID); err != nil {
		internalError(c, "同步秒杀库存失败", "商品已保存，但秒杀库存同步失败", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": spu})
}

// AdminUpdateProduct 后台更新 SPU
func AdminUpdateProduct(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的商品ID"})
		return
	}

	var req models.Spu
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequestError(c, "更新商品参数解析失败", "参数解析失败", err)
		return
	}

	var spu models.Spu
	if err := core.DB.First(&spu, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "商品未找到"})
		return
	}

	updates := map[string]interface{}{
		"category_id": req.CategoryID,
		"name":        req.Name,
		"subtitle":    req.Subtitle,
		"description": req.Description,
		"main_image":  req.MainImage,
		"images":      req.Images,
		"detail_html": req.DetailHTML,
		"is_seckill":  req.IsSeckill,
	}

	if err := core.DB.Model(&spu).Updates(updates).Error; err != nil {
		internalError(c, "更新商品失败", "更新商品失败，请稍后重试", err)
		return
	}
	if err := syncSeckillProductStock(c.Request.Context(), spu.ID); err != nil {
		internalError(c, "同步秒杀库存失败", "商品已保存，但秒杀库存同步失败", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "商品更新成功"})
}

// AdminToggleProductStatus 后台上下架商品
func AdminToggleProductStatus(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的商品ID"})
		return
	}

	var req struct {
		Status int `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequestError(c, "切换商品状态参数解析失败", "参数解析失败", err)
		return
	}

	var spu models.Spu
	if err := core.DB.First(&spu, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "商品未找到"})
		return
	}

	if err := core.DB.Model(&spu).Update("status", req.Status).Error; err != nil {
		internalError(c, "切换商品状态失败", "切换商品状态失败，请稍后重试", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "状态切换成功"})
}

// AdminAddSku 后台为指定 SPU 新增 SKU
func AdminAddSku(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	spuIDStr := c.Param("id")
	spuID, err := strconv.Atoi(spuIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的商品SPU ID"})
		return
	}

	var sku models.Sku
	if err := c.ShouldBindJSON(&sku); err != nil {
		badRequestError(c, "新增规格参数解析失败", "参数解析失败", err)
		return
	}
	sku.SpuID = uint(spuID)
	if msg := validateAdminSku(sku); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": msg})
		return
	}

	if err := core.DB.Create(&sku).Error; err != nil {
		internalError(c, "新增规格失败", "新增规格失败，请稍后重试", err)
		return
	}
	if err := syncSeckillSkuStock(c.Request.Context(), sku.ID); err != nil {
		internalError(c, "同步秒杀库存失败", "规格已保存，但秒杀库存同步失败", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": sku})
}

// AdminUpdateSku 后台编辑 SKU
func AdminUpdateSku(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	skuIDStr := c.Param("id")
	skuID, err := strconv.Atoi(skuIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的规格ID"})
		return
	}

	var req models.Sku
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequestError(c, "更新规格参数解析失败", "参数解析失败", err)
		return
	}
	if msg := validateAdminSku(req); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": msg})
		return
	}

	var sku models.Sku
	if err := core.DB.First(&sku, "id = ?", skuID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "规格未找到"})
		return
	}

	updates := map[string]interface{}{
		"title": req.Title,
		"specs": req.Specs,
		"price": req.Price,
		"stock": req.Stock,
	}

	if err := core.DB.Model(&sku).Updates(updates).Error; err != nil {
		internalError(c, "更新规格失败", "更新规格失败，请稍后重试", err)
		return
	}
	if err := syncSeckillSkuStock(c.Request.Context(), sku.ID); err != nil {
		internalError(c, "同步秒杀库存失败", "规格已保存，但秒杀库存同步失败", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "规格更新成功"})
}

func syncSeckillProductStock(ctx context.Context, spuID uint) error {
	if core.RedisClient == nil {
		return nil
	}
	var skus []models.Sku
	if err := core.DB.Preload("Spu").Where("spu_id = ?", spuID).Find(&skus).Error; err != nil {
		return err
	}
	for _, sku := range skus {
		if err := syncLoadedSeckillSkuStock(ctx, sku); err != nil {
			return err
		}
	}
	return nil
}

func syncSeckillSkuStock(ctx context.Context, skuID uint) error {
	if core.RedisClient == nil {
		return nil
	}
	var sku models.Sku
	if err := core.DB.Preload("Spu").First(&sku, "id = ?", skuID).Error; err != nil {
		return err
	}
	return syncLoadedSeckillSkuStock(ctx, sku)
}

func syncLoadedSeckillSkuStock(ctx context.Context, sku models.Sku) error {
	if sku.Spu == nil || !sku.Spu.IsSeckill {
		return nil
	}
	return core.RedisClient.Set(ctx, seckillStockKey(sku.ID), sku.Stock, 0).Err()
}

func validateAdminSpu(spu models.Spu) string {
	if strings.TrimSpace(spu.Name) == "" {
		return "商品名称不能为空"
	}
	if spu.CategoryID == 0 {
		return "商品分类必须大于 0"
	}
	if !validOptionalJSON(spu.Images) {
		return "商品图片必须是合法 JSON"
	}
	return ""
}

func validateAdminSku(sku models.Sku) string {
	if strings.TrimSpace(sku.Title) == "" {
		return "SKU 标题不能为空"
	}
	if sku.Price <= 0 {
		return "SKU 价格必须大于 0"
	}
	if sku.Stock < 0 {
		return "SKU 库存不能小于 0"
	}
	if !validOptionalJSON(sku.Specs) {
		return "SKU 规格必须是合法 JSON"
	}
	return ""
}

func validOptionalJSON(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || json.Valid([]byte(s))
}
