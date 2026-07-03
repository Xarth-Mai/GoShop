package handlers

import (
	"net/http"
	"strings"
	"time"

	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ReceiveCouponReq struct {
	CouponID uint `json:"couponId" binding:"required"`
}

type couponWithClaimed struct {
	models.Coupon
	Claimed bool `json:"claimed"`
}

// GetCoupons 获取可领取的优惠券列表
// @Summary 获取可领取优惠券
// @Tags promotion
// @Produce json
// @Success 200 {array} models.Coupon
// @Router /api/coupons [get]
func GetCoupons(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	now := time.Now()
	var coupons []models.Coupon
	// 查询在有效期内的卡券
	if err := core.ReplicaDB.Where("start_time <= ? AND end_time >= ?", now, now).Find(&coupons).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "获取优惠券列表失败: " + err.Error()})
		return
	}

	userID, loggedIn := optionalUserID(c)
	if !loggedIn {
		result := make([]couponWithClaimed, 0, len(coupons))
		for _, coupon := range coupons {
			result = append(result, couponWithClaimed{Coupon: coupon})
		}
		c.JSON(http.StatusOK, result)
		return
	}

	var claimedIDs []uint
	if err := core.ReplicaDB.Model(&models.UserCoupon{}).
		Where("user_id = ?", userID).
		Pluck("coupon_id", &claimedIDs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "获取优惠券领取状态失败: " + err.Error()})
		return
	}

	claimed := make(map[uint]bool, len(claimedIDs))
	for _, couponID := range claimedIDs {
		claimed[couponID] = true
	}
	result := make([]couponWithClaimed, 0, len(coupons))
	for _, coupon := range coupons {
		result = append(result, couponWithClaimed{Coupon: coupon, Claimed: claimed[coupon.ID]})
	}
	c.JSON(http.StatusOK, result)
}

func optionalUserID(c *gin.Context) (uint, bool) {
	if userIDVal, exists := c.Get("userId"); exists {
		userID, ok := userIDVal.(uint)
		return userID, ok
	}

	parts := strings.SplitN(c.GetHeader("Authorization"), " ", 2)
	if len(parts) != 2 || parts[0] != "Bearer" {
		return 0, false
	}
	payload, err := core.ParseAndVerifyToken(parts[1], "access")
	if err != nil {
		return 0, false
	}
	return payload.UserID, true
}

// GetUserCoupons 获取当前用户已拥有的可用卡券
// @Summary 获取我的优惠券
// @Tags promotion
// @Produce json
// @Success 200 {array} models.UserCoupon
// @Router /api/user-coupons [get]
func GetUserCoupons(c *gin.Context) {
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

	var userCoupons []models.UserCoupon
	// 查询未使用的、且关联的优惠券依然有效的卡券 (status = 0)
	err := core.ReplicaDB.Preload("Coupon").
		Joins("JOIN coupons ON coupons.id = user_coupons.coupon_id").
		Where("user_coupons.user_id = ? AND user_coupons.status = ? AND coupons.end_time >= ?", userID, models.UserCouponStatusAvailable, time.Now()).
		Find(&userCoupons).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "获取我的卡券失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, userCoupons)
}

// ReceiveCoupon 领取优惠券
// @Summary 领取优惠券
// @Tags promotion
// @Accept json
// @Produce json
// @Param body body ReceiveCouponReq true "领取参数"
// @Success 200 {object} map[string]interface{}
// @Router /api/user-coupons/receive [post]
func ReceiveCoupon(c *gin.Context) {
	userIDVal, exists := c.Get("userId")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "未登录"})
		return
	}
	userID := userIDVal.(uint)

	var req ReceiveCouponReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数解析失败"})
		return
	}

	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	tx := core.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"message": "领取卡券发生异常"})
		}
	}()

	var coupon models.Coupon
	now := time.Now()
	if err := tx.Set("gorm:query_option", "FOR UPDATE").Where("id = ? AND start_time <= ? AND end_time >= ?", req.CouponID, now, now).First(&coupon).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"message": "优惠券不存在或已过期，无法领取"})
		return
	}

	if coupon.RemainStock <= 0 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"message": "该优惠券已被领完"})
		return
	}

	var count int64
	if err := tx.Model(&models.UserCoupon{}).Where("user_id = ? AND coupon_id = ?", userID, req.CouponID).Count(&count).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"message": "校验领券记录失败"})
		return
	}
	if count >= int64(coupon.PerUserLimit) {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"message": "您已达到该卡券的领取限额"})
		return
	}

	res := tx.Model(&models.Coupon{}).Where("id = ? AND remain_stock > 0", req.CouponID).Update("remain_stock", gorm.Expr("remain_stock - 1"))
	if res.Error != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"message": "扣减卡券库存失败"})
		return
	}
	if res.RowsAffected != 1 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"message": "该优惠券已被领完"})
		return
	}

	userCoupon := models.UserCoupon{
		UserID:   userID,
		CouponID: req.CouponID,
		Status:   models.UserCouponStatusAvailable,
	}
	if err := tx.Create(&userCoupon).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"message": "领取卡券失败: " + err.Error()})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "提交事务失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "优惠券领取成功"})
}
