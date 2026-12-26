package middleware

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

func abortWithOpenAiMessage(c *gin.Context, statusCode int, message string, code ...types.ErrorCode) {
	codeStr := ""
	if len(code) > 0 {
		codeStr = string(code[0])
	}
	userId := c.GetInt("id")
	c.JSON(statusCode, gin.H{
		"error": gin.H{
			"message":       common.MessageWithRequestId(message, c.GetString(common.RequestIdKey)),
			"type":          "new_api_error",
			"code":          codeStr,
			"new_api_error": true,
		},
	})
	c.Abort()
	logger.Log(c, logger.Event{ErrorCode: codeStr, Message: fmt.Sprintf("user %d | %s", userId, message)})
}

func abortWithMidjourneyMessage(c *gin.Context, statusCode int, code int, description string) {
	c.JSON(statusCode, gin.H{
		"description":   description,
		"type":          "new_api_error",
		"code":          code,
		"new_api_error": true,
	})
	c.Abort()
	logger.LogError(c.Request.Context(), description)
}

func abortWithRateLimit(c *gin.Context, retryAfter int64, message string) {
	c.Header("Retry-After", strconv.FormatInt(max(1, retryAfter), 10))
	abortWithOpenAiMessage(c, http.StatusTooManyRequests, message)
}
