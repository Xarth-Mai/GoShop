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

func TestAdminGetUsers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutil.SetupTestDB(t)

	core.DB = db
	core.ReplicaDB = db

	// AutoMigrate User and Order tables
	err := db.AutoMigrate(&models.User{}, &models.Order{})
	if err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}

	// Create test users
	user1 := models.User{Username: "user1", Email: "user1@example.com", Role: "user", Status: 1}
	user2 := models.User{Username: "user2", Email: "user2@example.com", Phone: "15550000002", Role: "admin", Status: 1}
	db.Create(&user1)
	db.Create(&user2)

	// Create test orders for user1
	order1 := models.Order{ID: "ORDER1", UserID: user1.ID, Status: models.OrderStatusPaid, TotalAmount: 5000}
	order2 := models.Order{ID: "ORDER2", UserID: user1.ID, Status: models.OrderStatusCompleted, TotalAmount: 3000}
	db.Create(&order1)
	db.Create(&order2)

	r := gin.New()
	r.GET("/api/admin/users", AdminGetUsers)
	r.PUT("/api/admin/users/:id/status", AdminUpdateUserStatus)

	t.Run("Get users list with orders count", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/api/admin/users?page=1&pageSize=10", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status OK, got %d", w.Code)
		}

		var resp struct {
			Total    int64               `json:"total"`
			Page     int                 `json:"page"`
			PageSize int                 `json:"pageSize"`
			Data     []AdminUserResponse `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if resp.Total < 2 {
			t.Errorf("Expected total users >= 2, got %d", resp.Total)
		}

		// Find user1 and verify order count
		var foundUser1 bool
		for _, u := range resp.Data {
			if u.ID == user1.ID {
				foundUser1 = true
				if u.OrderCount != 2 {
					t.Errorf("Expected order count for user1 to be 2, got %d", u.OrderCount)
				}
				if u.Role != "user" {
					t.Errorf("Expected role for user1 to be 'user', got %s", u.Role)
				}
			}
		}
		if !foundUser1 {
			t.Error("user1 not found in response data")
		}
	})

	t.Run("Filter users by keyword", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/api/admin/users?keyword=15550000002", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status OK, got %d: %s", w.Code, w.Body.String())
		}

		var resp struct {
			Total int64               `json:"total"`
			Data  []AdminUserResponse `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}
		if resp.Total != 1 || len(resp.Data) != 1 || resp.Data[0].ID != user2.ID {
			t.Fatalf("expected only user2, got total=%d data=%+v", resp.Total, resp.Data)
		}
	})

	t.Run("Update user status", func(t *testing.T) {
		req, _ := http.NewRequest("PUT", "/api/admin/users/"+strconv.Itoa(int(user1.ID))+"/status", bytes.NewBufferString(`{"status":2}`))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}

		var updated models.User
		if err := db.First(&updated, user1.ID).Error; err != nil {
			t.Fatalf("find updated user: %v", err)
		}
		if updated.Status != 2 {
			t.Fatalf("status=%d, want 2", updated.Status)
		}
	})

	t.Run("Reject missing user status update", func(t *testing.T) {
		req, _ := http.NewRequest("PUT", "/api/admin/users/999999/status", bytes.NewBufferString(`{"status":2}`))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
		}
	})
}
