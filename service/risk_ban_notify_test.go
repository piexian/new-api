package service

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
)

func TestRiskBanInfoUserNotificationOmitsInternalReportDetails(t *testing.T) {
	info := RiskBanInfo{
		Source:          "secret-source",
		Dimension:       model.RiskBanDimensionUser,
		TriggerIP:       "203.0.113.42",
		UserId:          42,
		Username:        "secret-user",
		DisplayName:     "Secret User",
		Reason:          "secret-reason",
		DurationMinutes: 90,
		BannedAt:        1785650400,
		UnbanAt:         1785655800,
		OffenseCount:    3,
		TierLevel:       2,
		TierAction:      "secret-action",
		RuleId:          "secret-rule-id",
		RuleName:        "secret-rule-name",
		ErrorSample:     "secret-error-sample",
		TriggeredModels: "secret-model",
		AppealHint:      "Contact support for review.",
	}

	for _, language := range []string{i18n.LangEn, i18n.LangZhCN, i18n.LangZhTW} {
		t.Run(language, func(t *testing.T) {
			subject, content := info.userNotification(language)
			combined := subject + "\n" + content

			for _, internalValue := range []string{
				info.Source,
				info.TriggerIP,
				info.Username,
				info.DisplayName,
				info.Reason,
				info.TierAction,
				info.RuleId,
				info.RuleName,
				info.ErrorSample,
				info.TriggeredModels,
			} {
				assert.NotContains(t, combined, internalValue)
			}
			assert.Contains(t, content, "90")
			assert.Contains(t, content, formatRiskTime(info.UnbanAt))
			assert.Contains(t, content, info.AppealHint)
		})
	}
}

func TestRiskBanInfoUserEmailVariablesAreMinimal(t *testing.T) {
	info := RiskBanInfo{
		Source:          "error_ban",
		TriggerIP:       "203.0.113.42",
		UserId:          42,
		Username:        "example-user",
		DisplayName:     "Example User",
		Reason:          "raw risk reason",
		DurationMinutes: 90,
		UnbanAt:         1785655800,
		OffenseCount:    3,
		TierAction:      "disable_user",
		RuleId:          "invalid-key",
		RuleName:        "Invalid key",
		ErrorSample:     "raw upstream error",
		TriggeredModels: "secret-model",
		AppealHint:      "Contact support for review.",
	}

	variables := info.toUserEmailVariables(i18n.LangEn)
	assert.Equal(t, map[string]string{
		"ban_type":     "Temporary",
		"ban_duration": "90 minutes",
		"unban_at":     formatRiskTime(info.UnbanAt),
		"appeal_hint":  info.AppealHint,
	}, variables)
}

func TestRiskBanInfoAdminContentRetainsAuditDetails(t *testing.T) {
	info := RiskBanInfo{
		Source:          "error_ban",
		Dimension:       model.RiskBanDimensionIP,
		TriggerIP:       "203.0.113.42",
		Reason:          "risk reason",
		RuleId:          "invalid-key",
		RuleName:        "Invalid key",
		ErrorSample:     "raw upstream error",
		TriggeredModels: "secret-model",
	}

	content := info.adminContent()
	for _, detail := range []string{
		info.Source,
		info.TriggerIP,
		info.Reason,
		info.RuleId,
		info.RuleName,
		info.ErrorSample,
		info.TriggeredModels,
	} {
		assert.True(t, strings.Contains(content, detail), detail)
	}
}

func TestFormatBanDurationMinutes(t *testing.T) {
	assert.Equal(t, "-", formatBanDurationMinutes(0, i18n.LangZhCN))
	assert.Equal(t, "30 分钟", formatBanDurationMinutes(30, i18n.LangZhCN))
	assert.Equal(t, "1 小时", formatBanDurationMinutes(60, i18n.LangZhCN))
	assert.Equal(t, "90 分钟", formatBanDurationMinutes(90, i18n.LangZhCN))
	assert.Equal(t, "4 小时", formatBanDurationMinutes(240, i18n.LangZhCN))
	assert.Equal(t, "1 天", formatBanDurationMinutes(1440, i18n.LangZhCN))
	assert.Equal(t, "1 天 1 小时", formatBanDurationMinutes(1500, i18n.LangZhCN))
	assert.Equal(t, "7 天", formatBanDurationMinutes(10080, i18n.LangZhCN))
	assert.Equal(t, "30 天", formatBanDurationMinutes(43200, i18n.LangZhCN))

	assert.Equal(t, "30 分鐘", formatBanDurationMinutes(30, i18n.LangZhTW))
	assert.Equal(t, "4 小時", formatBanDurationMinutes(240, i18n.LangZhTW))
	assert.Equal(t, "7 天", formatBanDurationMinutes(10080, i18n.LangZhTW))

	assert.Equal(t, "1 minute", formatBanDurationMinutes(1, i18n.LangEn))
	assert.Equal(t, "90 minutes", formatBanDurationMinutes(90, i18n.LangEn))
	assert.Equal(t, "1 hour", formatBanDurationMinutes(60, i18n.LangEn))
	assert.Equal(t, "4 hours", formatBanDurationMinutes(240, i18n.LangEn))
	assert.Equal(t, "1 day", formatBanDurationMinutes(1440, i18n.LangEn))
	assert.Equal(t, "1 day 1 hour", formatBanDurationMinutes(1500, i18n.LangEn))
	assert.Equal(t, "7 days", formatBanDurationMinutes(10080, i18n.LangEn))
}

func TestRiskBanInfoPermanentBanLocalizationAndEmptyUnbanAt(t *testing.T) {
	info := RiskBanInfo{
		IsPermanent: true,
		UnbanAt:     0,
		AppealHint:  "Please contact support.",
	}

	enVars := info.toUserEmailVariables(i18n.LangEn)
	assert.Equal(t, map[string]string{
		"ban_type":     "Permanent",
		"ban_duration": "Permanent",
		"unban_at":     "",
		"appeal_hint":  "Please contact support.",
	}, enVars)

	zhVars := info.toUserEmailVariables(i18n.LangZhCN)
	assert.Equal(t, map[string]string{
		"ban_type":     "永久封禁",
		"ban_duration": "永久",
		"unban_at":     "",
		"appeal_hint":  "Please contact support.",
	}, zhVars)

	twVars := info.toUserEmailVariables(i18n.LangZhTW)
	assert.Equal(t, map[string]string{
		"ban_type":     "永久停用",
		"ban_duration": "永久",
		"unban_at":     "",
		"appeal_hint":  "Please contact support.",
	}, twVars)
}
