package handlers

import (
	"net/http"

	"GoShop/core"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func internalError(c *gin.Context, logMsg, userMsg string, err error) {
	logHandlerError(logMsg, err)
	c.JSON(http.StatusInternalServerError, gin.H{"message": userMsg})
}

func badRequestError(c *gin.Context, logMsg, userMsg string, err error) {
	logHandlerError(logMsg, err)
	c.JSON(http.StatusBadRequest, gin.H{"message": userMsg})
}

func forbiddenError(c *gin.Context, logMsg, userMsg string, err error) {
	logHandlerError(logMsg, err)
	c.JSON(http.StatusForbidden, gin.H{"message": userMsg})
}

func logHandlerError(msg string, err error) {
	if core.Logger != nil && err != nil {
		core.Logger.Warn(msg, zap.Error(err))
	}
}
