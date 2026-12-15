package model

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLocalizeAuditEventsRendersSummaryAndLabels(t *testing.T) {
	t.Parallel()

	items := []*AuditEvent{
		{
			Category: AuditCategoryCredential, Action: "channel.key_view", Outcome: AuditOutcomeSuccess,
			AuthMethod: "access_token", ResourceType: "channel",
			Summary: "Viewed channel key prod (ID: 7)",
			Details: `{"op":{"action":"channel.key_view","params":{"name":"prod","id":7}},"admin_info":{"admin_role":100}}`,
		},
		{
			Category: AuditCategoryAuth, Action: "auth.oauth_blocked", Outcome: AuditOutcomeBlocked,
			AuthMethod: "oauth:github", ResourceType: "user",
			Summary: "OAuth login blocked: account disabled",
			Details: `{"provider":"github","reason":"account_disabled"}`,
		},
		{
			Category: AuditCategoryAuth, Action: "auth.login_success", Outcome: AuditOutcomeSuccess,
			AuthMethod: "password", ResourceType: "user",
			Summary: "Logged in",
			Details: `{"op":{"action":"login","params":{"method":"password"}}}`,
		},
		{
			Category: AuditCategoryAdmin, Action: "custom.unknown", Outcome: AuditOutcomeError,
			Summary: "stored summary",
		},
	}

	LocalizeAuditEvents(items, LogLanguageZH)

	require.Equal(t, "查看了渠道密钥 prod（ID：7）", items[0].Summary)
	require.Equal(t, "查看渠道密钥", items[0].ActionLabel)
	require.Equal(t, "访问令牌", items[0].AuthMethodLabel)
	require.Equal(t, "渠道", items[0].ResourceTypeLabel)
	require.Equal(t, "OAuth 登录被拦截（github）：账号已被禁用", items[1].Summary)
	require.Equal(t, "OAuth（github）", items[1].AuthMethodLabel)
	require.Equal(t, "通过 password 登录成功", items[2].Summary)
	require.Equal(t, "登录", items[2].ActionLabel)
	require.Equal(t, "stored summary", items[3].Summary, "actions without a template must keep the stored summary")
	require.Equal(t, "custom.unknown", items[3].ActionLabel)

	LocalizeAuditEvents(items, LogLanguageEN)

	require.Equal(t, "Viewed channel key prod (ID: 7)", items[0].Summary)
	require.Equal(t, "View channel key", items[0].ActionLabel)
	require.Equal(t, "OAuth login blocked (github): account disabled", items[1].Summary)
	require.Equal(t, "OAuth (github)", items[1].AuthMethodLabel)
	require.Equal(t, "Logged in successfully via password", items[2].Summary)
}

func TestRenderAuditSummaryFromDetailsTranslatesReasonCodes(t *testing.T) {
	t.Parallel()

	details := EncodeAuditDetails(map[string]interface{}{"provider": "telegram", "reason": "user_not_found"})
	require.Equal(t, "Telegram 登录失败：账号不存在", RenderAuditSummaryFromDetails("auth.telegram_failure", details, LogLanguageZH))
	require.Equal(t, "Telegram login failed: account not found", RenderAuditSummaryFromDetails("auth.telegram_failure", details, LogLanguageEN))
	require.Equal(t, "退出了登录", RenderAuditSummaryFromDetails("session.logout", "", LogLanguageZH))
	require.Equal(t, "custom.unknown", RenderAuditSummaryFromDetails("custom.unknown", `{"a":1}`, LogLanguageZH))
	require.Equal(t, "撤销了会话 s-1", RenderAuditSummary("session.revoke", map[string]interface{}{"session_id": "s-1"}, LogLanguageZH))
}

var auditActionCallPatterns = []*regexp.Regexp{
	regexp.MustCompile(`record(?:ManageAudit(?:For)?|UserSecurityAudit)\([^,]+(?:,[^,]+)?,\s*"([a-z_]+\.[a-z_.0-9]+)"`),
	regexp.MustCompile(`recordAuthFailureAudit\([^,]+,\s*"([a-z_]+\.[a-z_.0-9]+)"`),
}
var auditRouteActionPattern = regexp.MustCompile(`:\s*"([a-z_]+\.[a-z_.0-9]+)",?\s*$`)
var auditEventActionPattern = regexp.MustCompile(`Action:\s*"([a-z_]+\.[a-z_.0-9]+)"`)
var auditEventOpenPattern = regexp.MustCompile(`AuditEvent\{`)

// recordedAuditActions 扫描源码，收集以字面量形式记录的审计动作键。
func recordedAuditActions(t *testing.T) map[string]bool {
	t.Helper()

	actions := map[string]bool{}
	for _, dir := range []string{"../controller", "../middleware", "../model", "../service"} {
		err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			source := string(raw)
			for _, pattern := range auditActionCallPatterns {
				for _, match := range pattern.FindAllStringSubmatch(source, -1) {
					actions[match[1]] = true
				}
			}
			withinEvent := 0
			for _, line := range strings.Split(source, "\n") {
				if strings.HasSuffix(path, "middleware/audit.go") {
					if match := auditRouteActionPattern.FindStringSubmatch(line); match != nil {
						actions[match[1]] = true
					}
				}
				if auditEventOpenPattern.MatchString(line) {
					withinEvent = 15
				}
				if withinEvent <= 0 {
					continue
				}
				if match := auditEventActionPattern.FindStringSubmatch(line); match != nil {
					actions[match[1]] = true
				}
				withinEvent--
			}
			return nil
		})
		require.NoError(t, err)
	}
	return actions
}

func TestRecordedAuditActionsHaveTemplatesAndLabels(t *testing.T) {
	t.Parallel()

	actions := recordedAuditActions(t)
	require.NotEmpty(t, actions)
	t.Logf("recorded audit actions: %d", len(actions))
	for action := range actions {
		if action == "generic" {
			continue
		}
		require.Contains(t, operationLogTemplates, action, "action %s has no summary template", action)
		_, hasLabel := auditActionLabels[action]
		require.True(t, hasLabel, "action %s has no label", action)
	}
	for action := range auditActionLabels {
		require.Contains(t, operationLogTemplates, action, "label for %s has no matching template", action)
	}
}
