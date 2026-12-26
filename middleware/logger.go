package middleware

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/gin-gonic/gin"
)

const RouteTagKey = "route_tag"
const SkipAccessLogKey = "skip_access_log"

const (
	AccessLogModeErrors = "errors"
	AccessLogModeAll    = "all"
	AccessLogModeOff    = "off"

	defaultSlowAccessLogThreshold = 5 * time.Second
)

func RouteTag(tag string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(RouteTagKey, tag)
		c.Next()
	}
}

func resolveAccessLogMode(rawMode string, debugEnabled bool) string {
	switch strings.ToLower(strings.TrimSpace(rawMode)) {
	case AccessLogModeOff:
		return AccessLogModeOff
	case AccessLogModeAll:
		return AccessLogModeAll
	case AccessLogModeErrors, "":
		if debugEnabled {
			return AccessLogModeAll
		}
		return AccessLogModeErrors
	default:
		if debugEnabled {
			return AccessLogModeAll
		}
		return AccessLogModeErrors
	}
}

func currentAccessLogMode() string {
	debugEnabled := common.DebugEnabled || strings.EqualFold(strings.TrimSpace(os.Getenv("DEBUG")), "true")
	return resolveAccessLogMode(os.Getenv("ACCESS_LOG_MODE"), debugEnabled)
}

func formatAccessLog(param gin.LogFormatterParams, mode string, slowThreshold time.Duration) string {
	if param.Keys != nil {
		if skip, _ := param.Keys[SkipAccessLogKey].(bool); skip {
			return ""
		}
	}
	switch mode {
	case AccessLogModeOff:
		return ""
	case AccessLogModeErrors:
		if param.StatusCode < 400 && param.Latency < slowThreshold {
			return ""
		}
	}
	var requestID string
	var tag string
	if param.Keys != nil {
		requestID, _ = param.Keys[common.RequestIdKey].(string)
		tag, _ = param.Keys[RouteTagKey].(string)
	}
	if tag == "" {
		tag = "web"
	}
	cfRay := ""
	if param.Request != nil {
		cfRay = strings.TrimSpace(param.Request.Header.Get(common.CloudflareRayHeader))
	}
	return fmt.Sprintf("[GIN] %s | %s | %s | %3d | %13v | %15s | %7s %s | cf-ray=%s\n",
		param.TimeStamp.Format("2006/01/02 - 15:04:05"),
		tag,
		requestID,
		param.StatusCode,
		param.Latency,
		param.ClientIP,
		param.Method,
		param.Path,
		cfRay,
	)
}

func recordAccessLog(param gin.LogFormatterParams, mode string) {
	if param.Keys != nil {
		if skip, _ := param.Keys[SkipAccessLogKey].(bool); skip {
			return
		}
	}
	path := strings.SplitN(param.Path, "?", 2)[0]
	category := "web"
	if param.Keys != nil {
		if tag, ok := param.Keys[RouteTagKey].(string); ok && tag != "" {
			category = tag
		}
	}
	level := logger.Info
	if param.StatusCode >= 500 {
		level = logger.Error
	} else if param.StatusCode >= 400 || param.Latency >= defaultSlowAccessLogThreshold {
		level = logger.Warn
	}
	ctx := context.Background()
	if param.Request != nil {
		ctx = param.Request.Context()
	}
	logger.Log(ctx, logger.Event{
		Level:      level,
		Category:   "access",
		Method:     param.Method,
		Path:       path,
		StatusCode: param.StatusCode,
		DurationMS: param.Latency.Milliseconds(),
		Message:    fmt.Sprintf("%s %s status=%d duration_ms=%d category=%s", param.Method, path, param.StatusCode, param.Latency.Milliseconds(), category),
	})
}

func SetUpLogger(server *gin.Engine) {
	mode := currentAccessLogMode()
	server.Use(gin.LoggerWithFormatter(func(param gin.LogFormatterParams) string {
		if param.Keys != nil {
			if requestID, ok := param.Keys[common.RequestIdKey].(string); ok && logger.ConsumeSkipAccessLog(requestID) {
				return ""
			}
		}
		if formatAccessLog(param, mode, defaultSlowAccessLogThreshold) == "" {
			return ""
		}
		recordAccessLog(param, mode)
		return ""
	}))
}
