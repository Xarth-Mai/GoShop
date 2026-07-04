package core

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"GoShop/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestNoStoreAPIMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(NoStoreAPIMiddleware())
	r.GET("/api/products/1", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })

	apiResp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/products/1", nil)
	r.ServeHTTP(apiResp, req)

	if got := apiResp.Header().Get("Cache-Control"); got != "no-cache, no-store, must-revalidate" {
		t.Fatalf("Cache-Control=%q", got)
	}
	if got := apiResp.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("Pragma=%q", got)
	}
	if got := apiResp.Header().Get("Expires"); got != "0" {
		t.Fatalf("Expires=%q", got)
	}

	healthResp := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(healthResp, req)

	if got := healthResp.Header().Get("Cache-Control"); got != "" {
		t.Fatalf("health Cache-Control=%q", got)
	}
}

func TestAuthMiddlewareRejectsFrozenUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	DB = db
	ReplicaDB = db

	user := models.User{Username: "frozen_api_user", Status: 2, Role: models.UserRoleUser}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	token, err := GenerateTokenWithRole(user.ID, user.Username, user.Role, time.Hour, "access")
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	r := gin.New()
	r.Use(AuthMiddleware())
	r.GET("/api/protected", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/api/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", w.Code, w.Body.String())
	}
}
