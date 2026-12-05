package handlers

import (
	"net/http"
	"strconv"
	"unicode"

	"GoShop/api/gen/inventorypb"
	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

// GetCategories 获取商品分类列表
// @Summary 获取商品分类
// @Tags product
// @Produce json
// @Success 200 {array} models.Category
// @Router /api/categories [get]
func GetCategories(c *gin.Context) {
	var categories []models.Category
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}
	if err := core.ReplicaDB.Order("sort_order asc").Find(&categories).Error; err != nil {
		internalError(c, "获取商品分类失败", "获取商品分类失败，请稍后重试", err)
		return
	}
	c.JSON(http.StatusOK, categories)
}

type CategoryNode struct {
	ID        uint            `json:"id"`
	ParentID  uint            `json:"parentId"`
	Name      string          `json:"name"`
	SortOrder int             `json:"sortOrder"`
	Children  []*CategoryNode `json:"children"`
}

// GetCategoriesTree 获取树形商品分类
// @Summary 获取树形商品分类
// @Tags product
// @Produce json
// @Success 200 {array} CategoryNode
// @Router /api/categories/tree [get]
func GetCategoriesTree(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	var categories []models.Category
	if err := core.ReplicaDB.Order("sort_order asc").Find(&categories).Error; err != nil {
		internalError(c, "获取商品分类树失败", "获取商品分类失败，请稍后重试", err)
		return
	}

	nodes := make(map[uint]*CategoryNode)
	for _, cat := range categories {
		nodes[cat.ID] = &CategoryNode{
			ID:        cat.ID,
			ParentID:  cat.ParentID,
			Name:      cat.Name,
			SortOrder: cat.SortOrder,
			Children:  []*CategoryNode{},
		}
	}

	var rootNodes []*CategoryNode
	for _, cat := range categories {
		node := nodes[cat.ID]
		if cat.ParentID == 0 {
			rootNodes = append(rootNodes, node)
		} else {
			if parent, ok := nodes[cat.ParentID]; ok {
				parent.Children = append(parent.Children, node)
			} else {
				rootNodes = append(rootNodes, node)
			}
		}
	}

	c.JSON(http.StatusOK, rootNodes)
}

// GetProducts 分页查询商品
// @Summary 分页查询商品
// @Tags product
// @Produce json
// @Param categoryId query int false "分类 ID"
// @Param keyword query string false "搜索关键词"
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Success 200 {object} map[string]interface{}
// @Router /api/products [get]
func GetProducts(c *gin.Context) {
	if injectProductFault(c) {
		return
	}
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}
	categoryIDStr := c.Query("categoryId")
	keyword := c.Query("keyword")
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

	query := core.ReplicaDB.Model(&models.Spu{}).Where("status = ?", 1)
	if categoryIDStr != "" {
		categoryID, err := strconv.Atoi(categoryIDStr)
		if err == nil && categoryID > 0 {
			query = query.Where("category_id = ?", categoryID)
		}
	}
	if keyword != "" {
		if containsChinese(keyword) {
			query = query.Where("name LIKE ? OR subtitle LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		} else {
			query = query.Where("search_vector @@ plainto_tsquery('simple', ?)", keyword)
		}
	}

	var total int64
	query.Count(&total)

	var products []models.Spu
	offset := (page - 1) * pageSize
	if err := query.Offset(offset).Limit(pageSize).Find(&products).Error; err != nil {
		internalError(c, "获取商品列表失败", "获取商品列表失败，请稍后重试", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
		"data":     products,
	})
}

// GetProduct 查询商品详情
// @Summary 查询商品详情
// @Tags product
// @Produce json
// @Param id path int true "SPU ID"
// @Success 200 {object} models.Spu
// @Failure 404 {object} map[string]interface{}
// @Router /api/products/{id} [get]
func GetProduct(c *gin.Context) {
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的商品ID"})
		return
	}

	var product models.Spu
	if err := core.ReplicaDB.Preload("Skus").First(&product, "id = ? AND status = ?", id, 1).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "商品未找到"})
		return
	}

	for i := range product.Skus {
		ctx, cancel, conn, err := core.GetGRPCConn("inventory", core.ReplicaDB)
		if err == nil {
			client := inventorypb.NewInventoryInternalServiceClient(conn)
			if stockResp, err := client.GetSkuInventory(ctx, &inventorypb.GetSkuInventoryRequest{SkuId: uint64(product.Skus[i].ID)}); err == nil {
				product.Skus[i].Stock = int(stockResp.GetAvailable())
			}
			cancel()
		}
	}

	c.JSON(http.StatusOK, product)
}

func containsChinese(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
