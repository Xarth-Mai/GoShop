package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"GoShop/config"
	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	testFaultKey = "goshop:practice2:test-faults"
	testFaultTTL = 15 * time.Minute
)

type TestFaults struct {
	ProductDelay   bool `json:"productDelay"`
	ProductError   bool `json:"productError"`
	CheckoutAmount bool `json:"checkoutAmount"`
}

func testFaultsEnabled() bool {
	// Both explicit opt-in and debug mode are required. Never activate in release mode.
	return os.Getenv("GOSHOP_ENABLE_TEST_FAULTS") == "true" &&
		config.GlobalConfig != nil && config.GlobalConfig.Server.Mode == "debug"
}

func readTestFaults(ctx context.Context) (TestFaults, error) {
	var faults TestFaults
	if !testFaultsEnabled() || core.RedisClient == nil {
		return faults, nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	raw, err := core.RedisClient.Get(ctx, testFaultKey).Result()
	if err == redis.Nil {
		return faults, nil
	}
	if err != nil {
		return faults, err
	}
	if err := json.Unmarshal([]byte(raw), &faults); err != nil {
		return TestFaults{}, err
	}
	return faults, nil
}

func activeTestFaults(ctx context.Context) TestFaults {
	faults, err := readTestFaults(ctx)
	if err != nil {
		// Fail closed: infrastructure errors cannot inject a fault.
		return TestFaults{}
	}
	return faults
}

func requireFaultAdmin(c *gin.Context) bool {
	if c.GetString("role") != models.UserRoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"message": "仅管理员可操作测试故障"})
		return false
	}
	return true
}

// GetTestFaults reports availability and the currently active switches.
// @Summary 获取测试故障开关
// @Tags admin
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Failure 403 {object} map[string]interface{}
// @Router /api/admin/engine/test-faults [get]
func GetTestFaults(c *gin.Context) {
	if !requireFaultAdmin(c) {
		return
	}
	enabled := testFaultsEnabled()
	if enabled && core.RedisClient == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "测试缓存未就绪"})
		return
	}
	faults, err := readTestFaults(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "读取故障配置失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"enabled": enabled, "faults": faults, "ttlSeconds": int(testFaultTTL.Seconds())})
}

// SetTestFaults replaces all switches together and automatically expires them.
// @Summary 设置测试故障开关
// @Tags admin
// @Accept json
// @Produce json
// @Param body body TestFaults true "三个开关的完整状态"
// @Success 200 {object} map[string]interface{}
// @Failure 403 {object} map[string]interface{}
// @Router /api/admin/engine/test-faults [put]
func SetTestFaults(c *gin.Context) {
	if !requireFaultAdmin(c) {
		return
	}
	if !testFaultsEnabled() {
		c.JSON(http.StatusForbidden, gin.H{"message": "测试故障开关未启用"})
		return
	}
	if core.RedisClient == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "测试缓存未就绪"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var faults TestFaults
	if err := c.ShouldBindJSON(&faults); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "无效的故障配置"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
	defer cancel()
	var err error
	if faults == (TestFaults{}) {
		err = core.RedisClient.Del(ctx, testFaultKey).Err()
	} else {
		var raw []byte
		raw, err = json.Marshal(faults)
		if err == nil {
			err = core.RedisClient.Set(ctx, testFaultKey, raw, testFaultTTL).Err()
		}
	}
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "保存故障配置失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"enabled": true, "faults": faults, "ttlSeconds": int(testFaultTTL.Seconds())})
}

// injectProductFault affects read-only product listing requests in the isolated environment.
func injectProductFault(c *gin.Context) bool {
	faults := activeTestFaults(c.Request.Context())
	if faults.ProductDelay {
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-c.Request.Context().Done():
			return true
		}
	}
	if faults.ProductError {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "测试注入：商品列表接口异常"})
		return true
	}
	return false
}
