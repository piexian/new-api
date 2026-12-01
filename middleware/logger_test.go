package middleware

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestResolveAccessLogMode(t *testing.T) {
	require.Equal(t, AccessLogModeErrors, resolveAccessLogMode("", false))
	require.Equal(t, AccessLogModeErrors, resolveAccessLogMode("errors", false))
	require.Equal(t, AccessLogModeErrors, resolveAccessLogMode("unknown", false))
	require.Equal(t, AccessLogModeAll, resolveAccessLogMode("all", false))
	require.Equal(t, AccessLogModeOff, resolveAccessLogMode("off", false))

	// DEBUG=true 且未显式设 off 时等同 all；显式设 off 仍关闭。
	require.Equal(t, AccessLogModeAll, resolveAccessLogMode("", true))
	require.Equal(t, AccessLogModeAll, resolveAccessLogMode("errors", true))
	require.Equal(t, AccessLogModeOff, resolveAccessLogMode("off", true))
	require.Equal(t, AccessLogModeOff, resolveAccessLogMode(" OFF ", true))
}

func TestFormatAccessLogModesAndSkipKey(t *testing.T) {
	req := httptest.NewRequest("GET", "/v1/models", nil)
	req.Header.Set(common.CloudflareRayHeader, "ray-123")
	base := func(status int, latency time.Duration, skip bool) gin.LogFormatterParams {
		keys := map[string]any{
			common.RequestIdKey: "req-1",
			RouteTagKey:         "api",
		}
		if skip {
			keys[SkipAccessLogKey] = true
		}
		return gin.LogFormatterParams{
			Request:    req,
			TimeStamp:  time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC),
			StatusCode: status,
			Latency:    latency,
			ClientIP:   "127.0.0.1",
			Method:     "GET",
			Path:       "/v1/models",
			Keys:       keys,
		}
	}

	// errors 模式：跳过常规 2xx/3xx，保留 4xx/5xx 与慢请求（>= 5s）。
	require.Empty(t, formatAccessLog(base(200, 100*time.Millisecond, false), AccessLogModeErrors, defaultSlowAccessLogThreshold))
	require.Empty(t, formatAccessLog(base(304, 2*time.Second, false), AccessLogModeErrors, defaultSlowAccessLogThreshold))
	errLine := formatAccessLog(base(429, 20*time.Millisecond, false), AccessLogModeErrors, defaultSlowAccessLogThreshold)
	require.Contains(t, errLine, "[GIN]")
	require.Contains(t, errLine, "429")
	require.Contains(t, errLine, "cf-ray=ray-123")
	slowLine := formatAccessLog(base(200, 5*time.Second, false), AccessLogModeErrors, defaultSlowAccessLogThreshold)
	require.Contains(t, slowLine, "[GIN]")
	require.Contains(t, slowLine, "200")

	// all 模式：记录常规 2xx，但仍遵守 SkipAccessLogKey。
	allLine := formatAccessLog(base(200, 10*time.Millisecond, false), AccessLogModeAll, defaultSlowAccessLogThreshold)
	require.Contains(t, allLine, "[GIN]")
	require.Empty(t, formatAccessLog(base(500, 10*time.Second, true), AccessLogModeAll, defaultSlowAccessLogThreshold))

	// off 模式：全部静默。
	require.Empty(t, formatAccessLog(base(500, 10*time.Second, false), AccessLogModeOff, defaultSlowAccessLogThreshold))

	// errors 模式下 SkipAccessLogKey 同样生效。
	require.Empty(t, formatAccessLog(base(500, 10*time.Second, true), AccessLogModeErrors, defaultSlowAccessLogThreshold))
}

func TestCurrentAccessLogModeReadsEnv(t *testing.T) {
	origDebug := common.DebugEnabled
	common.DebugEnabled = false
	t.Cleanup(func() { common.DebugEnabled = origDebug })

	t.Setenv("DEBUG", "")
	t.Setenv("ACCESS_LOG_MODE", "")
	require.Equal(t, AccessLogModeErrors, currentAccessLogMode())

	t.Setenv("ACCESS_LOG_MODE", "all")
	require.Equal(t, AccessLogModeAll, currentAccessLogMode())

	t.Setenv("DEBUG", "true")
	t.Setenv("ACCESS_LOG_MODE", "errors")
	require.Equal(t, AccessLogModeAll, currentAccessLogMode())

	t.Setenv("ACCESS_LOG_MODE", "off")
	require.Equal(t, AccessLogModeOff, currentAccessLogMode())
}
