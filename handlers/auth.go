package handlers

import (
	"net/http"
	"time"

	"GoShop/config"
	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type RegisterReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
	Email    string `json:"email"`
}

type LoginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type RefreshReq struct {
	RefreshToken string `json:"refreshToken" binding:"required"`
}

// SignKey 返回当前前端写操作签名所需的 HMAC key。
// @Summary 获取请求签名 key
// @Tags auth
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/auth/sign-key [get]
func SignKey(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"signKey": core.RequestSignSecret(),
	})
}

// Register 注册接口
// @Summary 用户注册
// @Tags auth
// @Accept json
// @Produce json
// @Param body body RegisterReq true "注册参数"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Router /api/auth/register [post]
func Register(c *gin.Context) {
	var req RegisterReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数解析失败"})
		return
	}

	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	// 检查用户名是否存在
	var count int64
	core.DB.Model(&models.User{}).Where("username = ?", req.Username).Count(&count)
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "用户名已存在"})
		return
	}

	// 密码 Hash 加密
	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "密码加密失败"})
		return
	}

	user := models.User{
		Username:     req.Username,
		PasswordHash: string(hashed),
		Email:        req.Email,
		Role:         models.UserRoleUser,
	}

	if err := core.DB.Create(&user).Error; err != nil {
		if core.Logger != nil {
			core.Logger.Warn("用户注册失败", zap.String("username", req.Username), zap.Error(err))
		}
		c.JSON(http.StatusInternalServerError, gin.H{"message": "用户注册失败，请稍后重试"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "注册成功"})
}

// Login 登录接口
// @Summary 用户登录
// @Tags auth
// @Accept json
// @Produce json
// @Param body body LoginReq true "登录参数"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Router /api/auth/login [post]
func Login(c *gin.Context) {
	var req LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数解析失败"})
		return
	}

	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	var user models.User
	if err := core.ReplicaDB.Where("username = ?", req.Username).First(&user).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "用户名或密码错误"})
		return
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "用户名或密码错误"})
		return
	}
	if user.Status != 1 {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "账号已冻结，请联系管理员"})
		return
	}

	// 签发 Token
	cfg := config.GlobalConfig.JWT
	accessToken, err := core.GenerateTokenWithRole(user.ID, user.Username, user.Role, time.Duration(cfg.Expire)*time.Second, "access")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "生成访问凭证失败"})
		return
	}

	refreshToken, err := core.GenerateTokenWithRole(user.ID, user.Username, user.Role, time.Duration(cfg.RefreshExpire)*time.Second, "refresh")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "生成刷新凭证失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"username":     user.Username,
		"role":         user.Role,
		"accessToken":  accessToken,
		"refreshToken": refreshToken,
	})
}

// Refresh 无感刷新凭证
// @Summary 刷新 access token
// @Tags auth
// @Accept json
// @Produce json
// @Param body body RefreshReq true "刷新参数"
// @Success 200 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{}
// @Router /api/auth/refresh [post]
func Refresh(c *gin.Context) {
	var req RefreshReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数解析失败"})
		return
	}

	payload, err := core.ParseAndVerifyToken(req.RefreshToken, "refresh")
	if err != nil {
		logHandlerError("刷新凭证校验失败", err)
		c.JSON(http.StatusUnauthorized, gin.H{"message": "刷新凭证无效或已过期"})
		return
	}
	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}
	db := core.ReplicaDB
	if db == nil {
		db = core.DB
	}
	var user models.User
	if err := db.Select("id", "status").First(&user, "id = ?", payload.UserID).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "刷新凭证无效或已过期"})
		return
	}
	if user.Status != 1 {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "账号已冻结，请联系管理员"})
		return
	}

	cfg := config.GlobalConfig.JWT
	newAccessToken, err := core.GenerateTokenWithRole(payload.UserID, payload.Username, payload.Role, time.Duration(cfg.Expire)*time.Second, "access")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "生成访问凭证失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"role":        payload.Role,
		"accessToken": newAccessToken,
	})
}

type UpdateProfileReq struct {
	Nickname string     `json:"nickname"`
	Avatar   string     `json:"avatar"`
	Gender   int        `json:"gender"`
	Birthday *time.Time `json:"birthday"`
}

// GetProfile 获取当前登录用户信息
func GetProfile(c *gin.Context) {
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

	var user models.User
	if err := core.ReplicaDB.First(&user, "id = ?", userID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户不存在"})
		return
	}

	c.JSON(http.StatusOK, user)
}

// UpdateProfile 更新当前登录用户信息
func UpdateProfile(c *gin.Context) {
	userIDVal, exists := c.Get("userId")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "未登录"})
		return
	}
	userID := userIDVal.(uint)

	var req UpdateProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequestError(c, "更新个人信息参数解析失败", "参数解析失败", err)
		return
	}

	if core.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "数据库未就绪"})
		return
	}

	var user models.User
	if err := core.DB.First(&user, "id = ?", userID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "用户不存在"})
		return
	}

	updates := map[string]interface{}{
		"nickname": req.Nickname,
		"avatar":   req.Avatar,
		"gender":   req.Gender,
		"birthday": req.Birthday,
	}

	if err := core.DB.Model(&user).Updates(updates).Error; err != nil {
		internalError(c, "更新个人信息失败", "更新个人信息失败，请稍后重试", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "个人信息更新成功"})
}
