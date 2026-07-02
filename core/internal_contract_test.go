package core_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

func TestInternalContract(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// 保存原本的 Token
	origToken := core.InternalToken
	core.InternalToken = "contract_test_secret_token"
	defer func() {
		core.InternalToken = origToken
	}()

	r := gin.New()
	internal := r.Group("/api/internal")
	internal.Use(core.InternalOnlyMiddleware())
	{
		internal.GET("/products/:id", func(c *gin.Context) {
			id, _ := strconv.Atoi(c.Param("id"))
			c.JSON(http.StatusOK, models.Sku{
				ID:    uint(id),
				Title: "Test Contract Sku",
				Price: 9900,
			})
		})

		internal.POST("/promotion/candidates", func(c *gin.Context) {
			var req map[string]interface{}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, []map[string]interface{}{
				{
					"userCouponId":   123,
					"available":      true,
					"discountAmount": 1000,
				},
			})
		})
	}

	ts := httptest.NewServer(r)
	defer ts.Close()

	// 解析 ts 地址的 port
	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse test server url failed: %v", err)
	}
	portStr := u.Port()
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("convert port failed: %v", err)
	}

	// 1. 验证携带正确 Token 的同步网络调用
	t.Run("Valid Token Call", func(t *testing.T) {
		var sku models.Sku
		// 目标端口就是测试服务器的端口，触发真实 HTTP 请求（因为本地端口存在，CallInternalService 不会 fallback）
		err := core.CallInternalService(nil, port, "GET", "/api/internal/products/45", nil, &sku)
		if err != nil {
			t.Fatalf("call internal service failed: %v", err)
		}
		if sku.ID != 45 || sku.Title != "Test Contract Sku" || sku.Price != 9900 {
			t.Errorf("unexpected contract response: %+v", sku)
		}
	})

	t.Run("Valid Token POST Candidates", func(t *testing.T) {
		var candidates []struct {
			UserCouponID   uint `json:"userCouponId"`
			Available      bool `json:"available"`
			DiscountAmount int  `json:"discountAmount"`
		}
		reqBody := map[string]interface{}{"userId": 1, "subtotal": 10000}
		err := core.CallInternalService(nil, port, "POST", "/api/internal/promotion/candidates", reqBody, &candidates)
		if err != nil {
			t.Fatalf("post call failed: %v", err)
		}
		if len(candidates) != 1 || candidates[0].UserCouponID != 123 || candidates[0].DiscountAmount != 1000 {
			t.Errorf("unexpected candidate: %+v", candidates)
		}
	})

	// 2. 验证错误 Token 会被拦截并返回 403
	t.Run("Invalid Token Rejection", func(t *testing.T) {
		req, err := http.NewRequest("GET", ts.URL+"/api/internal/products/45", nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}
		req.Header.Set("X-Internal-Token", "completely_wrong_token")

		client := &http.Client{}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("expected status 403 Forbidden, got %d", resp.StatusCode)
		}
	})
}
