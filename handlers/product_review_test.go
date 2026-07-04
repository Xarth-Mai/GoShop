package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"GoShop/core"
	"GoShop/internal/testutil"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

func TestProductReviewWorkflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "1")
	db := testutil.SetupTestDB(t)

	// Keep core.DB and core.ReplicaDB reference
	core.DB = db
	core.ReplicaDB = db

	// AutoMigrate models
	err := db.AutoMigrate(&models.User{}, &models.Order{}, &models.OrderItem{}, &models.ProductReview{}, &models.Sku{}, &models.Spu{}, &models.Role{}, &models.Permission{}, &models.RolePermission{})
	if err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}

	// Create test user and reuse seeded SKU.
	user := models.User{
		Username:     "buyer",
		PasswordHash: "pwd",
		Role:         "user",
	}
	db.Create(&user)

	var sku models.Sku
	if err := db.First(&sku, 1).Error; err != nil {
		t.Fatalf("find seeded sku: %v", err)
	}

	// Create completed order for user
	orderCompleted := models.Order{
		ID:            "ORDER-COMPLETED",
		UserID:        user.ID,
		Status:        models.OrderStatusCompleted,
		TotalAmount:   1000,
		PayableAmount: 1000,
		Items: []models.OrderItem{
			{
				SkuID:         sku.ID,
				Quantity:      1,
				Price:         1000,
				PayableAmount: 1000,
			},
		},
	}
	db.Create(&orderCompleted)

	// Create pending payment order
	orderPending := models.Order{
		ID:            "ORDER-PENDING",
		UserID:        user.ID,
		Status:        models.OrderStatusPendingPayment,
		TotalAmount:   1000,
		PayableAmount: 1000,
		Items: []models.OrderItem{
			{
				SkuID:         sku.ID,
				Quantity:      1,
				Price:         1000,
				PayableAmount: 1000,
			},
		},
	}
	db.Create(&orderPending)

	// Setup Gin router
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userId", user.ID)
		c.Set("username", user.Username)
		c.Set("role", user.Role)
		c.Next()
	})

	r.POST("/api/reviews", CreateReview)
	r.GET("/api/products/:id/reviews", GetProductReviews)
	r.PUT("/api/admin/reviews/:id/status", AdminUpdateReviewStatus)

	// 1. Test Reviewing Pending Payment Order (Should fail)
	t.Run("Pending Order Review Failure", func(t *testing.T) {
		reqBody := CreateReviewRequest{
			OrderID: "ORDER-PENDING",
			SkuID:   sku.ID,
			Rating:  5,
			Comment: "Nice",
		}
		jsonBytes, _ := json.Marshal(reqBody)
		req, _ := http.NewRequest("POST", "/api/reviews", bytes.NewBuffer(jsonBytes))
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)

		if resp.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request, got %d. Body: %s", resp.Code, resp.Body.String())
		}
	})

	// 2. Test Reviewing Completed Order (Should succeed)
	t.Run("Completed Order Review Success", func(t *testing.T) {
		reqBody := CreateReviewRequest{
			OrderID: "ORDER-COMPLETED",
			SkuID:   sku.ID,
			Rating:  5,
			Comment: "Excellent!",
		}
		jsonBytes, _ := json.Marshal(reqBody)
		req, _ := http.NewRequest("POST", "/api/reviews", bytes.NewBuffer(jsonBytes))
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)

		if resp.Code != http.StatusOK {
			t.Errorf("expected 200 OK, got %d. Body: %s", resp.Code, resp.Body.String())
		}

		// Verify comment is created in database
		var count int64
		db.Model(&models.ProductReview{}).Where("order_id = ? AND comment = ?", "ORDER-COMPLETED", "Excellent!").Count(&count)
		if count != 1 {
			t.Errorf("expected 1 review, got %d", count)
		}
	})

	// 3. Test Duplicate Review (Should fail)
	t.Run("Duplicate Review Failure", func(t *testing.T) {
		reqBody := CreateReviewRequest{
			OrderID: "ORDER-COMPLETED",
			SkuID:   sku.ID,
			Rating:  4,
			Comment: "Second try",
		}
		jsonBytes, _ := json.Marshal(reqBody)
		req, _ := http.NewRequest("POST", "/api/reviews", bytes.NewBuffer(jsonBytes))
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)

		if resp.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request for duplicate, got %d. Body: %s", resp.Code, resp.Body.String())
		}
	})

	t.Run("Admin Restore Review", func(t *testing.T) {
		var review models.ProductReview
		if err := db.First(&review, "order_id = ?", "ORDER-COMPLETED").Error; err != nil {
			t.Fatalf("find review: %v", err)
		}
		if err := db.Model(&review).Update("status", 2).Error; err != nil {
			t.Fatalf("hide review: %v", err)
		}

		req, _ := http.NewRequest("PUT", "/api/admin/reviews/"+strconv.Itoa(int(review.ID))+"/status", bytes.NewBufferString(`{"status":1}`))
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)
		if resp.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", resp.Code, resp.Body.String())
		}

		var updated models.ProductReview
		if err := db.First(&updated, review.ID).Error; err != nil {
			t.Fatalf("find updated review: %v", err)
		}
		if updated.Status != 1 {
			t.Fatalf("status=%d, want 1", updated.Status)
		}
	})
}
