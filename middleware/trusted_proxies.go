package middleware

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

var defaultTrustedProxyCIDRs = []string{
	"127.0.0.0/8",
	"::1",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"fc00::/7",
}

var defaultTrustedProxyHeaders = []string{
	"X-Forwarded-For",
	"X-Real-IP",
}

// ConfigureTrustedProxies controls which direct peers and forwarding headers
// may supply client IPs used by Gin's ClientIP method.
func ConfigureTrustedProxies(engine *gin.Engine) error {
	headers, err := parseTrustedProxyHeaders(os.Getenv("TRUSTED_PROXY_HEADERS"))
	if err != nil {
		return err
	}
	engine.RemoteIPHeaders = headers

	rawTrustedProxies := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	if rawTrustedProxies == "" {
		log.Print("WARNING: TRUSTED_PROXIES is unset or blank; trusting loopback, RFC 1918, and IPv6 ULA proxy addresses for compatibility. Set TRUSTED_PROXIES=none to trust no proxies, or configure explicit proxy IPs/CIDRs to replace these defaults.")
		return engine.SetTrustedProxies(defaultTrustedProxyCIDRs)
	}

	if strings.EqualFold(rawTrustedProxies, "none") {
		return engine.SetTrustedProxies(nil)
	}

	parts := strings.Split(rawTrustedProxies, ",")
	trustedProxies := make([]string, 0, len(parts))
	for _, part := range parts {
		trustedProxy := strings.TrimSpace(part)
		if trustedProxy == "" {
			continue
		}
		if strings.EqualFold(trustedProxy, "none") {
			return errors.New("TRUSTED_PROXIES=none must be used alone")
		}
		trustedProxies = append(trustedProxies, trustedProxy)
	}

	if len(trustedProxies) == 0 {
		return errors.New("TRUSTED_PROXIES does not contain an IP address or CIDR")
	}
	if err := engine.SetTrustedProxies(trustedProxies); err != nil {
		return fmt.Errorf("invalid TRUSTED_PROXIES: %w", err)
	}
	return nil
}

func parseTrustedProxyHeaders(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		headers := make([]string, len(defaultTrustedProxyHeaders))
		copy(headers, defaultTrustedProxyHeaders)
		return headers, nil
	}
	parts := strings.Split(trimmed, ",")
	headers := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		header := strings.TrimSpace(part)
		if header == "" {
			continue
		}
		if strings.ContainsAny(header, " \t\r\n:") {
			return nil, fmt.Errorf("invalid TRUSTED_PROXY_HEADERS header %q", header)
		}
		lower := strings.ToLower(header)
		if _, exists := seen[lower]; exists {
			continue
		}
		seen[lower] = struct{}{}
		headers = append(headers, header)
	}
	if len(headers) == 0 {
		return nil, errors.New("TRUSTED_PROXY_HEADERS does not contain any header name")
	}
	return headers, nil
}
