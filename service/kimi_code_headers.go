package service

import (
	"crypto/sha256"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"unicode"

	"github.com/QuantumNous/new-api/constant"
	"github.com/google/uuid"
)

var (
	kimiCodeHeaderBaseOnce sync.Once
	kimiCodeHeaderBase     map[string]string
)

// SanitizeKimiCodeASCII 清理 HTTP 头值中的非可见 ASCII 与控制字符。
func SanitizeKimiCodeASCII(value string) string {
	mapped := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e {
			return -1
		}
		return r
	}, value)
	return strings.TrimSpace(mapped)
}

// SanitizeKimiCodeErrorDetail 提取可安全展示/记录的错误摘要（去控制字符、截断 200 字符）。
func SanitizeKimiCodeErrorDetail(value string) string {
	mapped := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
	fields := strings.Fields(mapped)
	joined := strings.Join(fields, " ")
	runes := []rune(joined)
	if len(runes) > 200 {
		return string(runes[:200])
	}
	return joined
}

// KimiCodeDeviceHeaders 生成官方 Kimi Code CLI 2.11.0 身份头，不读取本机 CLI 的 device_id 文件。
func KimiCodeDeviceHeaders(deviceID string) map[string]string {
	kimiCodeHeaderBaseOnce.Do(func() {
		hostname := SanitizeKimiCodeASCIIValue(osHostname(), "unknown")
		osRelease := kimiCodeOSRelease()
		deviceModel := SanitizeKimiCodeASCIIValue(
			fmt.Sprintf("%s %s %s", kimiCodeOSLabel(), osRelease, kimiCodeNodeArch(runtime.GOARCH)),
			"unknown",
		)
		sum := sha256.Sum256([]byte(hostname + "\x00" + deviceModel))
		b := append([]byte(nil), sum[:16]...)
		b[6] = (b[6] & 0x0f) | 0x40
		b[8] = (b[8] & 0x3f) | 0x80
		derivedID := uuid.Must(uuid.FromBytes(b)).String()
		kimiCodeHeaderBase = map[string]string{
			"User-Agent":            constant.KimiCodeUserAgent,
			"X-Msh-Platform":        constant.KimiCodeCLIPlatform,
			"X-Msh-Version":         constant.KimiCodeCLIVersion,
			"X-Msh-Device-Name":     hostname,
			"X-Msh-Device-Model":    deviceModel,
			"X-Msh-Os-Version":      osRelease,
			"X-Msh-Device-Id":       derivedID,
			"X-Msh-Client-Metadata": constant.KimiCodeClientMetadata,
		}
	})
	headers := make(map[string]string, len(kimiCodeHeaderBase))
	for k, v := range kimiCodeHeaderBase {
		headers[k] = v
	}
	if id := SanitizeKimiCodeASCII(deviceID); id != "" {
		headers["X-Msh-Device-Id"] = id
	}
	return headers
}

func SanitizeKimiCodeASCIIValue(value, fallback string) string {
	if cleaned := SanitizeKimiCodeASCII(value); cleaned != "" {
		return cleaned
	}
	return fallback
}

func osHostname() string {
	hostname, _ := os.Hostname()
	return hostname
}

func kimiCodeOSRelease() string {
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
			return SanitizeKimiCodeASCIIValue(string(data), "unknown")
		}
	}
	return SanitizeKimiCodeASCIIValue(runtime.GOOS, "unknown")
}

func kimiCodeOSLabel() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	default:
		return runtime.GOOS
	}
}

func kimiCodeNodeArch(arch string) string {
	switch arch {
	case "amd64":
		return "x64"
	case "386":
		return "ia32"
	default:
		return arch
	}
}
