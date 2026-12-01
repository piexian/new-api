package common

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tidwall/gjson"
)

const RequestSessionIdentityKey = "request_session_identity"

var (
	sessionIDHeaders = []string{
		"x-opencode-session-id",
		"x-deepseek-harness-session-id",
		"x-claude-code-session-id",
		"x-astrbot-conversation-id",
		"session-id",
		"session_id",
		"x-session-id",
		"x-omp-session-id",
		"x-grok-conv-id",
		"x-amp-thread-id",
		"x-litellm-session-id",
		"x-conversation-id",
		"conversation-id",
		"conversation_id",
		"x-thread-id",
		"thread-id",
		"x-opencode-parent-session-id",
		"x-parent-session-id",
	}
	cacheKeyBodyPaths = []string{
		"prompt_cache_key",
		"cachedContent",
		"cached_content",
		"extra_body.google.cached_content",
	}
	sessionIDBodyPaths = []string{
		"litellm_session_id",
		"metadata.session_id",
		"session_id",
		"sessionId",
		"conversation_id",
	}
	googCachedContentPattern = regexp.MustCompile(`cachedContents/[A-Za-z0-9._-]+`)
)

// RequestSessionIdentity contains only identifiers supplied by the client.
// Capture it before applying channel overrides; never derive it from outbound requests.
type RequestSessionIdentity struct {
	SessionID     string
	SessionSource string
	CacheKey      string
	CacheSource   string
}

func NormalizeSessionIdentifier(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 512 || !utf8.ValidString(value) {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return value
}

// Hashing preserves case-sensitive identity even on case-insensitive SQL collations.
func SessionIdentifierHash(value string) string {
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func extractGoogleCachedContentParam(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, part := range strings.Split(raw, "&") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		candidate := part
		if key, value, found := strings.Cut(part, "="); found {
			if strings.EqualFold(strings.TrimSpace(key), "model") {
				continue
			}
			candidate = value
		}
		if unescaped, err := url.QueryUnescape(candidate); err == nil {
			candidate = unescaped
		}
		if match := googCachedContentPattern.FindString(candidate); match != "" {
			if normalized := NormalizeSessionIdentifier(match); normalized != "" {
				return normalized
			}
		}
	}
	return ""
}

func ExtractRequestSessionIdentity(headers http.Header, body []byte) RequestSessionIdentity {
	var identity RequestSessionIdentity
	opencode := headers.Get("x-opencode-client") != "" || headers.Get("x-opencode-project") != "" ||
		headers.Get("x-opencode-session") != "" ||
		strings.HasPrefix(strings.ToLower(headers.Get("User-Agent")), "opencode/") ||
		headers.Get("x-opencode-session-id") != "" ||
		headers.Get("x-opencode-parent-session-id") != ""
	for _, name := range sessionIDHeaders {
		if name == "x-session-id" && opencode {
			continue
		}
		if value := NormalizeSessionIdentifier(headers.Get(name)); value != "" {
			identity.SessionID, identity.SessionSource = value, "header:"+name
			break
		}
	}
	if identity.SessionID == "" {
		if raw := strings.TrimSpace(headers.Get("x-codex-turn-metadata")); raw != "" && gjson.Valid(raw) {
			parsed := gjson.Parse(raw)
			if parsed.IsObject() {
				for _, field := range []string{"session_id", "thread_id"} {
					v := parsed.Get(field)
					if v.Type == gjson.String {
						if value := NormalizeSessionIdentifier(v.Str); value != "" {
							identity.SessionID, identity.SessionSource = value, "header:x-codex-turn-metadata."+field
							break
						}
					}
				}
			}
		}
	}
	for _, name := range []string{"x-opencode-session", "x-session-affinity"} {
		if value := NormalizeSessionIdentifier(headers.Get(name)); value != "" {
			identity.CacheKey, identity.CacheSource = value, "header:"+name
			break
		}
	}
	validBody := len(body) > 0 && gjson.ValidBytes(body)
	if identity.CacheKey == "" && validBody {
		for _, path := range cacheKeyBodyPaths {
			key := gjson.GetBytes(body, path)
			if key.Type == gjson.String {
				if value := NormalizeSessionIdentifier(key.Str); value != "" {
					identity.CacheKey, identity.CacheSource = value, "body:"+path
					break
				}
			}
		}
	}
	if identity.CacheKey == "" {
		if value := extractGoogleCachedContentParam(headers.Get("x-goog-request-params")); value != "" {
			identity.CacheKey, identity.CacheSource = value, "header:x-goog-request-params"
		}
	}
	if identity.CacheKey == "" && opencode {
		if value := NormalizeSessionIdentifier(headers.Get("x-session-id")); value != "" {
			identity.CacheKey, identity.CacheSource = value, "header:x-session-id"
		}
	}
	if !validBody {
		return identity
	}
	if identity.SessionID == "" {
		metadata := gjson.GetBytes(body, "metadata.user_id")
		if metadata.Type == gjson.String {
			var embedded struct {
				SessionID string `json:"session_id"`
			}
			if UnmarshalJsonStr(metadata.Str, &embedded) == nil {
				identity.SessionID = NormalizeSessionIdentifier(embedded.SessionID)
			} else if strings.HasPrefix(metadata.Str, "user_") {
				account := strings.Index(metadata.Str, "_account_")
				if account > len("user_") {
					_, session, found := strings.Cut(metadata.Str[account+len("_account_"):], "_session_")
					if found {
						identity.SessionID = NormalizeSessionIdentifier(session)
					}
				}
			}
			if identity.SessionID != "" {
				identity.SessionSource = "body:metadata.user_id.session_id"
			}
			// Kimi's Anthropic adapter puts the session ID directly in user_id.
			// Require an explicit client identity: for a generic Anthropic SDK this
			// same field can be an account ID. Structured metadata must still use
			// the session_id extraction above, never the entire JSON string.
			userAgent := strings.ToLower(strings.TrimSpace(headers.Get("User-Agent")))
			kimi := strings.HasPrefix(userAgent, "kimicli/") || strings.HasPrefix(userAgent, "kimi-code-desktop/") ||
				strings.EqualFold(strings.TrimSpace(headers.Get("X-Msh-Platform")), "kimi_cli")
			plain := NormalizeSessionIdentifier(metadata.Str)
			structured := strings.HasPrefix(plain, "{") || strings.HasPrefix(plain, "[") ||
				(strings.HasPrefix(plain, "user_") && strings.Contains(plain, "_account_"))
			if identity.SessionID == "" && kimi && plain != "" && !structured {
				identity.SessionID, identity.SessionSource = plain, "body:metadata.user_id"
			}
		}
	}
	if identity.SessionID == "" {
		for _, path := range sessionIDBodyPaths {
			field := gjson.GetBytes(body, path)
			if field.Type == gjson.String {
				if value := NormalizeSessionIdentifier(field.Str); value != "" {
					identity.SessionID, identity.SessionSource = value, "body:"+path
					break
				}
			}
		}
	}
	if identity.SessionID == "" {
		conv := gjson.GetBytes(body, "conversation")
		if conv.Type == gjson.String {
			if value := NormalizeSessionIdentifier(conv.Str); value != "" {
				identity.SessionID, identity.SessionSource = value, "body:conversation"
			}
		} else if conv.IsObject() {
			convID := conv.Get("id")
			if convID.Type == gjson.String {
				if value := NormalizeSessionIdentifier(convID.Str); value != "" {
					identity.SessionID, identity.SessionSource = value, "body:conversation.id"
				}
			}
		}
	}
	return identity
}
