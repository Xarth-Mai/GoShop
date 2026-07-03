package handlers

import (
	"context"
	"net/http"

	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

// Reset 系统一键重置接口 (清除 Redis 记录和测试数据库订单)
func Reset(c *gin.Context) {
	ctx := context.Background()

	// 重置 Redis 缓存
	if core.RedisClient != nil {
		for _, skuID := range seckillSkuIDs {
			core.RedisClient.Set(ctx, seckillStockKey(skuID), 87, 0)
		}
		core.RedisClient.Del(ctx, "seckill:delay_queue")
		core.RedisClient.Del(ctx, "seckill:delay_queue:processing")
		core.RedisClient.Del(ctx, "delay:order_payment_timeout")
		core.RedisClient.Del(ctx, "delay:order_payment_timeout:processing")
		core.RedisClient.Del(ctx, "seckill:logs")
	}

	// 删除测试生成的普通与秒杀演示订单
	if core.DB != nil {
		core.DB.Where("order_id LIKE ? OR order_id LIKE ?", "GS-%", "SK-%").Delete(&models.OrderPromotionAllocation{})
		core.DB.Where("order_id LIKE ? OR order_id LIKE ?", "GS-%", "SK-%").Delete(&models.OrderStateLog{})
		core.DB.Where("payment_order_id LIKE ?", "PAY-%").Delete(&models.PaymentTransaction{})
		core.DB.Where("order_id LIKE ? OR order_id LIKE ?", "GS-%", "SK-%").Delete(&models.RefundOrder{})
		core.DB.Where("biz_id LIKE ? OR biz_id LIKE ?", "PAY-GS-%", "PAY-SK-%").Delete(&models.AccountingEntry{})
		core.DB.Where("biz_id LIKE ? OR biz_id LIKE ?", "REF-GS-%", "REF-SK-%").Delete(&models.AccountingEntry{})
		core.DB.Where("after_sale_id LIKE ? OR after_sale_id LIKE ?", "AS-GS-%", "AS-SK-%").Delete(&models.AfterSaleItem{})
		core.DB.Where("order_id LIKE ? OR order_id LIKE ?", "GS-%", "SK-%").Delete(&models.AfterSaleOrder{})
		core.DB.Where("order_id LIKE ? OR order_id LIKE ?", "GS-%", "SK-%").Delete(&models.PaymentOrder{})
		core.DB.Where("order_id LIKE ? OR order_id LIKE ?", "GS-%", "SK-%").Delete(&models.OrderItem{})
		core.DB.Where("order_id LIKE ? OR order_id LIKE ?", "GS-%", "SK-%").Delete(&models.InventoryJournal{})
		core.DB.Where("order_id LIKE ? OR order_id LIKE ?", "GS-%", "SK-%").Delete(&models.InventoryReservation{})
		core.DB.Where("id LIKE ? OR id LIKE ?", "GS-%", "SK-%").Delete(&models.Order{})
		core.DB.Where("order_id LIKE ? OR order_id LIKE ?", "GS-%", "SK-%").Delete(&models.DeadLetterOrder{})
		core.DB.Where("aggregate_id LIKE ? OR aggregate_id LIKE ?", "GS-%", "SK-%").Delete(&models.OutboxEvent{})
		// 恢复所有的卡券和购物车
		core.DB.Exec("UPDATE user_coupons SET status = 0, used_at = NULL, locked_order_id = '', locked_at = NULL")
	}

	c.JSON(http.StatusOK, gin.H{"status": "reset"})
}
