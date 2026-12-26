package logger

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	RequestIDKey = "X-Oneapi-Request-Id"
	Debug        = "DEBUG"
	Info         = "INFO"
	Warn         = "WARN"
	Error        = "ERROR"
	Fatal        = "FATAL"
)

// Event contains a snapshot, never a request, header map or response body.
type Event struct {
	EventID     string `json:"event_id"`
	CreatedAt   int64  `json:"created_at"`
	Level       string `json:"level"`
	Category    string `json:"category"`
	InstanceID  string `json:"instance_id"`
	RequestID   string `json:"request_id"`
	UserID      int    `json:"user_id"`
	TokenID     int    `json:"token_id"`
	ModelName   string `json:"model_name"`
	GroupName   string `json:"group_name"`
	ChannelID   int    `json:"channel_id"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	StatusCode  int    `json:"status_code"`
	DurationMS  int64  `json:"duration_ms"`
	ErrorCode   string `json:"error_code"`
	Message     string `json:"message"`
	RepeatCount int    `json:"repeat_count"`
	FirstSeenAt int64  `json:"first_seen_at"`
	LastSeenAt  int64  `json:"last_seen_at"`
	Extra       string `json:"extra"`
}

var instanceID = func() string {
	if id := os.Getenv("RUNTIME_LOG_INSTANCE_ID"); id != "" {
		return bounded(id, 64)
	}
	host, err := os.Hostname()
	if err != nil {
		return uuid.NewString()
	}
	return bounded(host, 64)
}()

func InstanceID() string { return instanceID }

func bounded(value string, n int) string {
	value = strings.ToValidUTF8(value, "�")
	value = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, value)
	if len(value) <= n {
		return value
	}
	for n > 0 && !utf8.RuneStart(value[n]) {
		n--
	}
	return strings.Clone(value[:n])
}

var (
	payloadPattern = regexp.MustCompile(`(?i)(?:\b(?:request|response)?[ _-]?body|params|verify_info|lastStreamData|response|payload|[a-z_]+_image_result)\s*[:=]\s*.+`)
	secretPattern  = regexp.MustCompile(`(?i)\b(?:authorization|proxy-authorization|cookie|set-cookie|x-api-key|x-goog-api-key|api[_-]?key|secret|client_secret|password|passwd|access[_-]?token|refresh[_-]?token|id[_-]?token|token|key|signature|session[_-]?secret)\b["']?\s*[:=]\s*.+`)
	bearerPattern  = regexp.MustCompile(`(?i)\b(?:bearer\s+|basic\s+|sk-)[^\s,;"']+`)
	queryPattern   = regexp.MustCompile(`\?[^\s"']*=[^\s"']*`)
	dsnPattern     = regexp.MustCompile(`(?i)(?:\w+://|\b)[^\s/@:]+:[^\s@]+@`)
)

// Drop the entire sensitive suffix, including quoted or escaped payloads.
func sanitize(value string) string {
	if value == "" {
		return ""
	}
	value = bounded(value, 4096)
	if strings.Contains(value, `\"`) {
		value = strings.ReplaceAll(value, `\"`, `"`)
	}
	value = payloadPattern.ReplaceAllString(value, "[payload omitted]")
	value = secretPattern.ReplaceAllString(value, "[redacted]")
	value = bearerPattern.ReplaceAllString(value, "[redacted]")
	value = dsnPattern.ReplaceAllString(value, "[redacted]@")
	return queryPattern.ReplaceAllString(value, "?[redacted]")
}

func prepare(ctx context.Context, e Event) Event {
	if c, ok := ctx.(*gin.Context); ok && c == nil {
		ctx = nil
	}
	if ctx != nil {
		e.RequestID, _ = ctx.Value(RequestIDKey).(string)
		if c, ok := ctx.(*gin.Context); ok {
			e.UserID = c.GetInt("id")
			e.TokenID = c.GetInt("token_id")
			e.ChannelID = c.GetInt("channel_id")
			if e.ModelName == "" {
				e.ModelName = c.GetString("original_model")
			}
			if e.GroupName == "" {
				e.GroupName = c.GetString("group")
				if e.GroupName == "" {
					e.GroupName = c.GetString("user_group")
				}
			}
			if c.Request != nil {
				e.Method = c.Request.Method
				e.Path = c.FullPath()
				if e.Path == "" {
					e.Path = c.Request.URL.Path
				}
			}
			if e.Category == "" {
				e.Category = c.GetString("route_tag")
			}
		}
	}
	if e.Category == "" {
		e.Category = "system"
	}
	if e.Level == "" {
		e.Level = Info
	}
	e.EventID = uuid.NewString()
	e.InstanceID = instanceID
	e.CreatedAt = time.Now().UnixMilli()
	if e.FirstSeenAt == 0 {
		e.FirstSeenAt = e.CreatedAt
	}
	if e.LastSeenAt == 0 {
		e.LastSeenAt = e.CreatedAt
	}
	if e.RepeatCount == 0 {
		e.RepeatCount = 1
	}
	e.Path, _, _ = strings.Cut(e.Path, "?")
	e.Path = bounded(sanitize(e.Path), 512)
	e.Method = bounded(e.Method, 16)
	e.Category = bounded(e.Category, 32)
	e.ModelName = bounded(sanitize(e.ModelName), 128)
	e.GroupName = bounded(sanitize(e.GroupName), 64)
	e.RequestID = bounded(e.RequestID, 64)
	e.ErrorCode = bounded(e.ErrorCode, 64)
	e.Message = sanitize(e.Message)
	if e.Category == "system" && isNoAvailableChannel(e) {
		e.Category = "distributor"
	}
	e.Extra = ""
	return e
}

func (e Event) line() []byte {
	id := e.RequestID
	if id == "" {
		id = "SYSTEM"
	}
	stamp := time.UnixMilli(e.CreatedAt).Format("2006/01/02 - 15:04:05")
	return []byte(fmt.Sprintf("[%s] %s | %s | %s | %s\n", e.Level, stamp, id, e.Category, e.Message))
}
