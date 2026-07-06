package core

import (
	"errors"
	"fmt"
	"time"

	"GoShop/config"
	"GoShop/models"

	"github.com/golang-jwt/jwt/v5"
)

type TokenPayload struct {
	UserID    uint   `json:"userId"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	Exp       int64  `json:"exp"`
	TokenType string `json:"type"` // "access" 或 "refresh"
}

type customClaims struct {
	UserID    uint   `json:"userId"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	TokenType string `json:"type"`
	jwt.RegisteredClaims
}

// GenerateToken 签发 Token (Access 或 Refresh)
func GenerateToken(userID uint, username string, duration time.Duration, tokenType string) (string, error) {
	return GenerateTokenWithRole(userID, username, models.UserRoleUser, duration, tokenType)
}

// GenerateTokenWithRole 签发带角色信息的 Token。
func GenerateTokenWithRole(userID uint, username, role string, duration time.Duration, tokenType string) (string, error) {
	secret := "goshop_jwt_hmac_secret"
	if config.GlobalConfig != nil && config.GlobalConfig.JWT.Secret != "" {
		secret = config.GlobalConfig.JWT.Secret
	}
	if role == "" {
		role = models.UserRoleUser
	}

	claims := customClaims{
		UserID:    userID,
		Username:  username,
		Role:      role,
		TokenType: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(duration)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// ParseAndVerifyToken 校验并解析 Token
func ParseAndVerifyToken(tokenStr string, expectedType string) (*TokenPayload, error) {
	secret := "goshop_jwt_hmac_secret"
	if config.GlobalConfig != nil && config.GlobalConfig.JWT.Secret != "" {
		secret = config.GlobalConfig.JWT.Secret
	}

	token, err := jwt.ParseWithClaims(tokenStr, &customClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*customClaims); ok && token.Valid {
		if claims.TokenType != expectedType {
			return nil, fmt.Errorf("invalid token type: expected %s, got %s", expectedType, claims.TokenType)
		}
		
		var exp int64
		if claims.ExpiresAt != nil {
			exp = claims.ExpiresAt.Unix()
		}
		if claims.Role == "" {
			claims.Role = models.UserRoleUser
		}
		
		return &TokenPayload{
			UserID:    claims.UserID,
			Username:  claims.Username,
			Role:      claims.Role,
			Exp:       exp,
			TokenType: claims.TokenType,
		}, nil
	}

	return nil, errors.New("invalid token claims")
}
