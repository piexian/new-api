package common

import (
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/logger"
)

// SysLog is kept as a compatibility alias for the unified runtime logger.
func SysLog(s string) { logger.LogInfo(nil, s) }

// SysError is kept as a compatibility alias for the unified runtime logger.
func SysError(s string) { logger.LogError(nil, s) }

// FatalLog is kept as a compatibility alias for the unified runtime logger.
func FatalLog(v ...any) { logger.LogFatal(v...) }

func LogStartupSuccess(startTime time.Time, port string) {
	lines := []string{fmt.Sprintf("%s %s ready in %d ms", SystemName, Version, time.Since(startTime).Milliseconds())}
	if !SessionCookieSecure {
		lines = append(lines, "Warning: SESSION_COOKIE_SECURE is not enabled")
	}
	if !IsRunningInContainer() {
		lines = append(lines, "Local: http://localhost:"+port)
	}
	for _, ip := range GetNetworkIps() {
		lines = append(lines, "Network: http://"+ip+":"+port)
	}
	logger.LogInfo(nil, strings.Join(lines, "; "))
}
