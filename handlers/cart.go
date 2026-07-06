package handlers

import (
	"net/http"
	"strconv"
	"time"

	"GoShop/api/gen/productpb"
	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CartSaveReq struct {
	SkuID    uint `json:"skuId" binding:"required"`
	Quantity int  `json:"quantity" binding:"required"`
}

type SyncItem struct {
	SkuID    uint `json:"skuId" binding:"required"`
	Quantity int  `json:"quantity" binding:"required"`
}

type CartSyncReq struct {
	Items []SyncItem `json:"items" binding:"required"`
}

type cartProductSummary struct {
	SkuID   uint   `json:"skuId"`
	SpuID   uint   `json:"spuId"`
	SpuName string `json:"spuName"`
	SkuName string `json:"skuName"`
	Price   int    `json:"price"`
	Image   string `json:"image"`
}

func fetchCartProductSummary(skuID uint) (cartProductSummary, error) {
	ctx, cancel, conn, err := core.GetGRPCConn("product", core.DB)
	if err != nil {
		return cartProductSummary{}, err
	}
	defer cancel()
	client := productpb.NewProductInternalServiceClient(conn)
	resp, err := client.GetCartSummary(ctx, &productpb.GetCartSummaryRequest{SkuId: uint64(skuID)})
	if err != nil {
		return cartProductSummary{}, err
	}
	return cartProductSummary{
		SkuID:   uint(resp.GetSkuId()),
		SpuID:   uint(resp.GetSpuId()),
		SpuName: resp.GetSpuName(),
		SkuName: resp.GetSkuName(),
		Price:   int(resp.GetPrice()),
		Image:   resp.GetImage(),
	}, nil
}

// GetCart 获取当前用户的云端购物车
// @Summary 获取购物车
// @Tags cart
// @Produce json
// @Success 200 {array} map[string]interface{}
// @Router /api/cart [get]
func GetCart(c *gin.Context) {
	userIDVal, exists := c.Get("userId")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "未登录"})
		return
	}
	userID := userIDVal.(uint)

	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	var dbItems []models.CartItem
	if err := core.ReplicaDB.Where("user_id = ?", userID).Find(&dbItems).Error; err != nil {
		internalError(c, "获取购物车失败", "获取购物车失败，请稍后重试", err)
		return
	}

	// 组装成前端熟悉的 CartItem 格式
	type ResponseCartItem struct {
		SkuID    uint   `json:"skuId"`
		SpuID    uint   `json:"spuId"`
		SpuName  string `json:"spuName"`
		SkuName  string `json:"skuName"`
		Price    int    `json:"price"`
		Quantity int    `json:"quantity"`
		Image    string `json:"image"`
	}

	responseList := make([]ResponseCartItem, 0, len(dbItems))
	for _, item := range dbItems {
		summary, err := fetchCartProductSummary(item.SkuID)
		if err != nil {
			continue
		}
		responseList = append(responseList, ResponseCartItem{
			SkuID:    item.SkuID,
			SpuID:    summary.SpuID,
			SpuName:  summary.SpuName,
			SkuName:  summary.SkuName,
			Price:    summary.Price,
			Quantity: item.Quantity,
			Image:    summary.Image,
		})
	}

	c.JSON(http.StatusOK, responseList)
}

// AddOrUpdateCart 添加或更新云端购物车数量
// @Summary 添加或更新购物车
// @Tags cart
// @Accept json
// @Produce json
// @Param body body CartSaveReq true "购物车项"
// @Success 200 {object} map[string]interface{}
// @Router /api/cart [post]
func AddOrUpdateCart(c *gin.Context) {
	userIDVal, exists := c.Get("userId")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "未登录"})
		return
	}
	userID := userIDVal.(uint)

	var req CartSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	if _, err := fetchCartProductSummary(req.SkuID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "商品规格不存在"})
		return
	}

	newQty := req.Quantity
	if newQty < 1 {
		newQty = 1
	}

	cartItem := models.CartItem{
		UserID:   userID,
		SkuID:    req.SkuID,
		Quantity: newQty,
	}
	if err := core.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "sku_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"quantity", "updated_at"}),
	}).Create(&cartItem).Error; err != nil {
		internalError(c, "加入购物车失败", "加入购物车失败，请稍后重试", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "云端购物车更新成功"})
}

// RemoveFromCart 移除购物车中某项
// @Summary 删除购物车项
// @Tags cart
// @Produce json
// @Param skuId path int true "SKU ID"
// @Success 200 {object} map[string]interface{}
// @Router /api/cart/{skuId} [delete]
func RemoveFromCart(c *gin.Context) {
	userIDVal, exists := c.Get("userId")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "未登录"})
		return
	}
	userID := userIDVal.(uint)

	skuIdStr := c.Param("skuId")
	skuID, err := strconv.Atoi(skuIdStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的商品规格 ID"})
		return
	}

	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	core.DB.Where("user_id = ? AND sku_id = ?", userID, skuID).Delete(&models.CartItem{})
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "删除成功"})
}

// SyncCart 批量同步本地购物车至云端
// @Summary 同步购物车
// @Tags cart
// @Accept json
// @Produce json
// @Param body body CartSyncReq true "同步项"
// @Success 200 {object} map[string]interface{}
// @Router /api/cart/sync [post]
func SyncCart(c *gin.Context) {
	userIDVal, exists := c.Get("userId")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "未登录"})
		return
	}
	userID := userIDVal.(uint)

	var req CartSyncReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	for _, item := range req.Items {
		if _, err := fetchCartProductSummary(item.SkuID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "商品规格不存在"})
			return
		}
	}

	tx := core.DB.Begin()
	if tx.Error != nil {
		internalError(c, "购物车同步事务启动失败", "同步失败，请稍后重试", tx.Error)
		return
	}

	for _, item := range req.Items {
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "sku_id"}},
			DoUpdates: clause.Assignments(map[string]interface{}{
				"quantity":   gorm.Expr("cart_items.quantity + ?", item.Quantity),
				"updated_at": time.Now(),
			}),
		}).Create(&models.CartItem{
			UserID:   userID,
			SkuID:    item.SkuID,
			Quantity: item.Quantity,
		}).Error; err != nil {
			tx.Rollback()
			internalError(c, "购物车同步失败", "同步失败，请稍后重试", err)
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		tx.Rollback()
		internalError(c, "购物车同步提交失败", "同步失败，请稍后重试", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "云端同步合并完成"})
}
