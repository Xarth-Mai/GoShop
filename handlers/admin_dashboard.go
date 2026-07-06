package handlers

import (
	"fmt"
	"net/http"
	"sort"
	"time"

	"GoShop/api/gen/aftersalepb"
	"GoShop/api/gen/productpb"
	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

type TopProduct struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type CategorySale struct {
	Name  string `json:"name"`
	Value int64  `json:"value"` // cents
}

type skuSaleRow struct {
	SkuID uint
	Qty   int
	Value int64
}

// AdminGetDashboardStats 获取后台数据看板
// @Summary 获取后台数据看板
// @Tags admin
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/admin/dashboard/stats [get]
func AdminGetDashboardStats(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	// 1. 获取基本订单总数
	var ordersCount int64
	core.ReplicaDB.Model(&models.Order{}).Count(&ordersCount)

	// 2. 今日新增订单 & 今日销售额
	now := time.Now()
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	var todayOrdersCount int64
	core.ReplicaDB.Model(&models.Order{}).Where("created_at >= ?", startOfToday).Count(&todayOrdersCount)

	var todayRevenue int64
	core.ReplicaDB.Model(&models.Order{}).
		Where("status IN ? AND created_at >= ?", []int{models.OrderStatusPaid, models.OrderStatusShipped, models.OrderStatusCompleted}, startOfToday).
		Select("COALESCE(SUM(CASE WHEN payable_amount > 0 THEN payable_amount ELSE total_amount END), 0)").
		Row().Scan(&todayRevenue)

	paidStatuses := []int{models.OrderStatusPaid, models.OrderStatusShipped, models.OrderStatusCompleted}
	var paidOrdersCount int64
	core.ReplicaDB.Model(&models.Order{}).Where("status IN ?", paidStatuses).Count(&paidOrdersCount)

	var totalRevenue int64
	core.ReplicaDB.Model(&models.Order{}).
		Where("status IN ?", paidStatuses).
		Select("COALESCE(SUM(CASE WHEN payable_amount > 0 THEN payable_amount ELSE total_amount END), 0)").
		Row().Scan(&totalRevenue)

	// 3. 待处理退款单
	var pendingRefundCount int64
	ctx, cancel, conn, err := core.GetGRPCConn("aftersale", core.DB)
	if err == nil {
		client := aftersalepb.NewAfterSaleInternalServiceClient(conn)
		if resp, err := client.GetPendingAfterSaleCount(ctx, &aftersalepb.GetPendingAfterSaleCountRequest{}); err == nil {
			pendingRefundCount = resp.GetCount()
		}
		cancel()
	}

	// 4. 热销商品排行榜前 5。订单服务只聚合 sku_id，商品名称通过产品服务内部契约补齐。
	var skuRows []skuSaleRow
	core.ReplicaDB.Table("order_items").
		Select("sku_id, SUM(quantity) as qty, SUM(payable_amount) as value").
		Group("sku_id").
		Order("qty desc").
		Limit(5).
		Scan(&skuRows)

	var topSoldProducts []TopProduct
	for _, row := range skuRows {
		summary := productSummaryForDashboard(row.SkuID)
		topSoldProducts = append(topSoldProducts, TopProduct{Name: summary.Name, Count: row.Qty})
	}

	// 5. 五笔最新订单
	var recentOrders []models.Order
	core.ReplicaDB.Order("created_at desc").Limit(5).Find(&recentOrders)

	var allSkuRows []skuSaleRow
	core.ReplicaDB.Table("order_items").
		Select("sku_id, SUM(quantity) as qty, SUM(payable_amount) as value").
		Group("sku_id").
		Scan(&allSkuRows)

	categoryTotals := map[string]int64{}
	for _, row := range allSkuRows {
		summary := productSummaryForDashboard(row.SkuID)
		categoryTotals[summary.CategoryName] += row.Value
	}

	var categorySales []CategorySale
	for name, value := range categoryTotals {
		categorySales = append(categorySales, CategorySale{Name: name, Value: value})
	}
	sort.Slice(categorySales, func(i, j int) bool { return categorySales[i].Value > categorySales[j].Value })

	c.JSON(http.StatusOK, gin.H{
		"ordersCount":        ordersCount,
		"paidOrdersCount":    paidOrdersCount,
		"totalRevenue":       totalRevenue,
		"todayOrdersCount":   todayOrdersCount,
		"todayRevenue":       todayRevenue,
		"pendingRefundCount": pendingRefundCount,
		"topSoldProducts":    topSoldProducts,
		"recentOrders":       recentOrders,
		"categorySales":      categorySales,
	})
}

func productSummaryForDashboard(skuID uint) struct {
	Name         string
	CategoryName string
} {
	ctx, cancel, conn, err := core.GetGRPCConn("product", core.DB)
	if err != nil {
		return struct {
			Name         string
			CategoryName string
		}{Name: fmt.Sprintf("SKU-%d", skuID), CategoryName: "未分类"}
	}
	defer cancel()
	client := productpb.NewProductInternalServiceClient(conn)
	resp, err := client.GetCartSummary(ctx, &productpb.GetCartSummaryRequest{SkuId: uint64(skuID)})
	if err != nil {
		return struct {
			Name         string
			CategoryName string
		}{Name: fmt.Sprintf("SKU-%d", skuID), CategoryName: "未分类"}
	}
	
	categoryName := resp.GetCategoryName()
	if categoryName == "" {
		categoryName = "未分类"
	}
	return struct {
		Name         string
		CategoryName string
	}{Name: resp.GetSpuName(), CategoryName: categoryName}
}
