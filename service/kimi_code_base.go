package service

import (
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/constant"
)

var kimiCodeEndpointSuffixes = []string{
	"/v1/messages/count_tokens",
	"/v1/chat/completions",
	"/v1/messages",
	"/v1/responses",
	"/v1/models",
	"/v1/usages",
}

func normalizeKimiCodeRegion(region string) string {
	if strings.EqualFold(strings.TrimSpace(region), "global") {
		return "global"
	}
	return "cn"
}

// DefaultKimiCodeBaseURL 返回区域对应的官方推理根地址。
func DefaultKimiCodeBaseURL(region string) string {
	if normalizeKimiCodeRegion(region) == "global" {
		return constant.KimiCodeDefaultBaseURLGlobal
	}
	return constant.KimiCodeDefaultBaseURLCN
}

func kimiCodeOAuthHost(region string) string {
	if override := strings.TrimSpace(kimiCodeOAuthHostOverrideForTest); override != "" {
		return strings.TrimRight(override, "/")
	}
	if normalizeKimiCodeRegion(region) == "global" {
		return constant.KimiCodeOAuthHostGlobal
	}
	return constant.KimiCodeOAuthHostCN
}

func isOfficialKimiAPIHost(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "api.kimi.com", "api.kimi.ai":
		return true
	default:
		return false
	}
}

// NormalizeKimiCodeBaseURL 把用户填写的推理地址归一化为不带 /v1 的推理根。
func NormalizeKimiCodeBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return constant.KimiCodeDefaultBaseURLCN
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return constant.KimiCodeDefaultBaseURLCN
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if isOfficialKimiAPIHost(u.Hostname()) {
		path := strings.ToLower(strings.TrimRight(u.Path, "/"))
		if path == "" || path == "/coding" || path == "/coding/v1" {
			return u.Scheme + "://" + u.Host + "/coding"
		}
	}
	root := trimmed
	for _, suffix := range kimiCodeEndpointSuffixes {
		if len(root) >= len(suffix) && strings.EqualFold(root[len(root)-len(suffix):], suffix) {
			root = strings.TrimRight(root[:len(root)-len(suffix)], "/")
			break
		}
	}
	if len(root) >= 3 && strings.EqualFold(root[len(root)-3:], "/v1") {
		root = strings.TrimRight(root[:len(root)-3], "/")
	}
	return strings.TrimRight(root, "/")
}

// KimiCodeAPIBase 返回 <推理根>/v1，非合法 HTTP(S) 地址时返回 false。
func KimiCodeAPIBase(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return constant.KimiCodeDefaultBaseURLCN + "/v1", true
	}
	u, err := url.Parse(strings.TrimRight(trimmed, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Hostname() == "" {
		return "", false
	}
	root := NormalizeKimiCodeBaseURL(trimmed)
	parsedRoot, err := url.Parse(root)
	if err != nil || parsedRoot.Host == "" {
		return "", false
	}
	return root + "/v1", true
}

// RegionFromKimiCodeBaseURL 优先取合法 keyRegion，否则按 baseURL 域名推断区域。
func RegionFromKimiCodeBaseURL(baseURL, keyRegion string) string {
	switch strings.ToLower(strings.TrimSpace(keyRegion)) {
	case "cn":
		return "cn"
	case "global":
		return "global"
	}
	if u, err := url.Parse(strings.TrimSpace(baseURL)); err == nil && strings.Contains(strings.ToLower(u.Host), "kimi.ai") {
		return "global"
	}
	return "cn"
}
