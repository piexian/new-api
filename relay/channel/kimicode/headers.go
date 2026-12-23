package kimicode

import (
	"net/http"

	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func setupKimiCodeHeaders(c *gin.Context, req *http.Header, accessToken, deviceID string, isStream bool, isClaude bool) {
	clear(*req)
	req.Set("Content-Type", "application/json")
	if isStream {
		req.Set("Accept", "text/event-stream")
	} else {
		req.Set("Accept", "application/json")
	}
	req.Set("Authorization", "Bearer "+accessToken)
	req.Del("x-api-key")
	if isClaude {
		req.Set("anthropic-version", "2023-06-01")
	}
	for name, value := range service.KimiCodeDeviceHeaders(deviceID) {
		req.Set(name, value)
	}
	if c != nil && c.Request != nil {
		for _, value := range c.Request.Header.Values("X-Claude-Code-Session-Id") {
			if value != "" {
				req.Add("X-Claude-Code-Session-Id", value)
				break
			}
		}
	}
}
