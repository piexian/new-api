package service

import (
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/risk_setting"
	"github.com/gin-gonic/gin"
)

func canCacheJSONBodyForSessionIdentity(c *gin.Context, contentType string) bool {
	if c.Request.Body == nil {
		return false
	}
	switch c.Request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
	default:
		return false
	}
	if strings.TrimSpace(c.GetHeader("Upgrade")) != "" {
		return false
	}
	return strings.Contains(contentType, "application/json")
}

// CaptureRequestSessionIdentity runs after the distributor has cached the original
// request body and before any channel configuration can rewrite it.
func CaptureRequestSessionIdentity(c *gin.Context) {
	if !risk_setting.GetRiskCenterSetting().SessionRecordingEnabled || c == nil || c.Request == nil {
		return
	}
	if _, exists := c.Get(common.RequestSessionIdentityKey); exists {
		return
	}
	var body []byte
	contentType := strings.ToLower(c.GetHeader("Content-Type"))
	// Never consume multipart uploads or WebSocket handshakes.
	if !strings.Contains(contentType, "multipart/") {
		if cached, ok := c.Get(common.KeyBodyStorage); ok {
			if storage, ok := cached.(common.BodyStorage); ok {
				body, _ = storage.Bytes()
			}
		} else if cached, ok := c.Get(common.KeyRequestBody); ok {
			body, _ = cached.([]byte)
		} else if canCacheJSONBodyForSessionIdentity(c, contentType) {
			if storage, err := common.GetBodyStorage(c); err == nil {
				body, _ = storage.Bytes()
				_, _ = storage.Seek(0, io.SeekStart)
				c.Request.Body = io.NopCloser(storage)
			}
		}
	}
	c.Set(common.RequestSessionIdentityKey, common.ExtractRequestSessionIdentity(c.Request.Header, body))
}
