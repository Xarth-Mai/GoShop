package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"GoShop/config"
	"GoShop/core"
	"GoShop/internal/testutil"
	"GoShop/models"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

func TestFrozenUserCannotLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	origConfig := config.GlobalConfig
	config.GlobalConfig = &config.Config{JWT: config.JWT{Expire: 3600, RefreshExpire: 7200}}
	defer func() { config.GlobalConfig = origConfig }()

	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := db.Create(&models.User{
		Username:     "frozen_login_user",
		PasswordHash: string(hash),
		Status:       2,
		Role:         models.UserRoleUser,
	}).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}

	r := gin.New()
	r.POST("/api/auth/login", Login)
	req, _ := http.NewRequest("POST", "/api/auth/login", bytes.NewBufferString(`{"username":"frozen_login_user","password":"secret"}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", w.Code, w.Body.String())
	}
}
