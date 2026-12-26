package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
)

const (
	UnbanSourceAdmin   = "admin"
	UnbanSourceRisk    = "risk"
	UnbanSourceExpired = "expired"
)

func init() {
	model.SetTopUpCompletedHook(NotifyTopUpCompleted)
	model.SetSubscriptionCompletedHook(NotifySubscriptionCompleted)
	model.SetUserBanRestoredHook(NotifyUserBanRestored)
}

func queueTransactionalEmail(userId int, event string, variables map[string]string) {
	if userId <= 0 {
		return
	}
	gopool.Go(func() {
		user, err := model.GetUserById(userId, false)
		if err != nil || user == nil {
			common.SysLog(fmt.Sprintf("failed to load user %d for email event %s: %v", userId, event, err))
			return
		}
		setting := user.GetSetting()
		if !setting.AllowsNotification(notificationEventCategory(event)) {
			return
		}
		receiver := strings.TrimSpace(setting.NotificationEmail)
		if receiver == "" {
			receiver = strings.TrimSpace(user.Email)
		}
		if receiver == "" {
			return
		}
		if _, exists := variables["username"]; exists && strings.TrimSpace(variables["username"]) == "" {
			variables["username"] = user.Username
		}
		if _, exists := variables["display_name"]; exists && strings.TrimSpace(variables["display_name"]) == "" {
			displayName := strings.TrimSpace(user.DisplayName)
			if displayName == "" {
				displayName = user.Username
			}
			variables["display_name"] = displayName
		}
		if err := SendTemplatedEmail(event, setting.Language, receiver, variables); err != nil && !errors.Is(err, common.ErrDuplicateEmailSuppressed) {
			common.SysLog(fmt.Sprintf("failed to send email event %s to user %d: %v", event, userId, err))
		}
	})
}

func NotifyTopUpCompleted(event model.TopUpCompletedEvent) {
	if event.UserId <= 0 || event.QuotaAdded <= 0 {
		return
	}
	common.ResetQuotaNotificationSendLocks(event.UserId, BillingSourceWallet, 0)
	completedAt := event.CompletedAt
	if completedAt <= 0 {
		completedAt = time.Now().Unix()
	}
	queueTransactionalEmail(event.UserId, EmailTemplateEventTopUpSucceeded, map[string]string{
		"user_id":          fmt.Sprintf("%d", event.UserId),
		"order_no":         event.OrderNo,
		"quota_added":      operation_setting.FormatQuota(int(event.QuotaAdded)),
		"payment_amount":   fmt.Sprintf("%.2f", event.PaymentAmount),
		"payment_method":   event.PaymentMethod,
		"payment_provider": event.PaymentProvider,
		"completed_at":     formatEmailTimestamp(completedAt),
	})
}

func NotifySubscriptionCompleted(event model.SubscriptionCompletedEvent) {
	if !shouldNotifySubscriptionCompleted(event) {
		return
	}
	nextResetAt := "-"
	if event.NextResetTime > 0 {
		nextResetAt = formatEmailTimestamp(event.NextResetTime)
	}
	queueTransactionalEmail(event.UserId, EmailTemplateEventSubscriptionSucceeded, map[string]string{
		"user_id":             fmt.Sprintf("%d", event.UserId),
		"subscription_id":     fmt.Sprintf("%d", event.SubscriptionId),
		"plan_id":             fmt.Sprintf("%d", event.PlanId),
		"subscription_name":   event.PlanTitle,
		"amount_total":        operation_setting.FormatQuota(int(event.AmountTotal)),
		"start_at":            formatEmailTimestamp(event.StartTime),
		"end_at":              formatEmailTimestamp(event.EndTime),
		"next_reset_at":       nextResetAt,
		"reset_period":        event.ResetPeriod,
		"payment_amount":      fmt.Sprintf("%.2f", event.PaymentAmount),
		"payment_method":      event.PaymentMethod,
		"payment_provider":    event.PaymentProvider,
		"subscription_source": event.SubscriptionSource,
	})
}

func shouldNotifySubscriptionCompleted(event model.SubscriptionCompletedEvent) bool {
	return event.UserId > 0 && event.SubscriptionId > 0 && event.SubscriptionSource != "auto"
}

func NotifySubscriptionExpired(event model.ExpiredSubscriptionInfo) {
	if event.UserId <= 0 || event.SubscriptionId <= 0 {
		return
	}
	queueTransactionalEmail(event.UserId, EmailTemplateEventSubscriptionExpired, map[string]string{
		"user_id":               fmt.Sprintf("%d", event.UserId),
		"subscription_id":       fmt.Sprintf("%d", event.SubscriptionId),
		"plan_id":               fmt.Sprintf("%d", event.PlanId),
		"subscription_name":     event.PlanTitle,
		"expired_at":            formatEmailTimestamp(event.ExpiredAt),
		"subscription_source":   event.SubscriptionSource,
		"allow_wallet_overflow": fmt.Sprintf("%t", event.AllowWalletOverflow),
	})
}

func formatBanDurationMinutes(minutes int64, language string) string {
	if minutes <= 0 {
		return "-"
	}
	locale := NormalizeEmailTemplateLocale(language)
	pluralizeEn := func(value int64, singular, plural string) string {
		if value == 1 {
			return fmt.Sprintf("1 %s", singular)
		}
		return fmt.Sprintf("%d %s", value, plural)
	}

	if minutes >= 1440 {
		days := minutes / 1440
		remMinutes := minutes % 1440
		remHours := remMinutes / 60
		remMins := remMinutes % 60
		switch locale {
		case i18n.LangZhTW:
			parts := []string{fmt.Sprintf("%d 天", days)}
			if remHours > 0 {
				parts = append(parts, fmt.Sprintf("%d 小時", remHours))
			}
			if remMins > 0 {
				parts = append(parts, fmt.Sprintf("%d 分鐘", remMins))
			}
			return strings.Join(parts, " ")
		case i18n.LangEn:
			parts := []string{pluralizeEn(days, "day", "days")}
			if remHours > 0 {
				parts = append(parts, pluralizeEn(remHours, "hour", "hours"))
			}
			if remMins > 0 {
				parts = append(parts, pluralizeEn(remMins, "minute", "minutes"))
			}
			return strings.Join(parts, " ")
		default:
			parts := []string{fmt.Sprintf("%d 天", days)}
			if remHours > 0 {
				parts = append(parts, fmt.Sprintf("%d 小时", remHours))
			}
			if remMins > 0 {
				parts = append(parts, fmt.Sprintf("%d 分钟", remMins))
			}
			return strings.Join(parts, " ")
		}
	}

	if minutes >= 60 && minutes%60 == 0 {
		hours := minutes / 60
		switch locale {
		case i18n.LangZhTW:
			return fmt.Sprintf("%d 小時", hours)
		case i18n.LangEn:
			return pluralizeEn(hours, "hour", "hours")
		default:
			return fmt.Sprintf("%d 小时", hours)
		}
	}

	switch locale {
	case i18n.LangZhTW:
		return fmt.Sprintf("%d 分鐘", minutes)
	case i18n.LangEn:
		return pluralizeEn(minutes, "minute", "minutes")
	default:
		return fmt.Sprintf("%d 分钟", minutes)
	}
}

func NotifyAccountDisabled(user model.User) {
	if user.Id <= 0 {
		return
	}
	language := NormalizeEmailTemplateLocale(user.GetSetting().Language)
	reason := strings.TrimSpace(user.DisableReason)
	if reason == "" {
		switch language {
		case i18n.LangZhTW:
			reason = "帳號已被管理員停用"
		case i18n.LangEn:
			reason = "Your account has been disabled by an administrator."
		default:
			reason = "账号已被管理员禁用"
		}
	}
	displayName := strings.TrimSpace(user.DisplayName)
	if displayName == "" {
		displayName = user.Username
	}
	var banType, banDuration, unbanAt string
	if user.DisabledUntil > 0 {
		minutes := (user.DisabledUntil - time.Now().Unix() + 59) / 60
		if minutes < 1 {
			minutes = 1
		}
		banDuration = formatBanDurationMinutes(minutes, language)
		unbanAt = formatEmailTimestamp(user.DisabledUntil)
		switch language {
		case i18n.LangZhTW:
			banType = "暫時停用"
		case i18n.LangEn:
			banType = "Temporary"
		default:
			banType = "临时封禁"
		}
	} else {
		unbanAt = ""
		switch language {
		case i18n.LangZhTW:
			banType = "永久停用"
			banDuration = "永久"
		case i18n.LangEn:
			banType = "Permanent"
			banDuration = "Permanent"
		default:
			banType = "永久封禁"
			banDuration = "永久"
		}
	}
	queueTransactionalEmail(user.Id, EmailTemplateEventUserDisabled, map[string]string{
		"user_id":        fmt.Sprintf("%d", user.Id),
		"username":       user.Username,
		"display_name":   displayName,
		"disable_reason": reason,
		"disabled_at":    formatEmailTimestamp(time.Now().Unix()),
		"ban_type":       banType,
		"ban_duration":   banDuration,
		"unban_at":       unbanAt,
	})
}

func NotifyAccountEnabled(user model.User, source string) {
	if user.Id <= 0 {
		return
	}
	notifyAccountEnabled(user.Id, user.Username, user.DisplayName, time.Now().Unix(), source)
}

func NotifyUserBanRestored(event model.UserBanRestoredEvent) {
	if event.UserId <= 0 {
		return
	}
	restoredAt := event.RestoredAt
	if restoredAt <= 0 {
		restoredAt = time.Now().Unix()
	}
	notifyAccountEnabled(event.UserId, event.Username, event.DisplayName, restoredAt, UnbanSourceExpired)
}

func notifyAccountEnabled(userId int, username, displayName string, enabledAt int64, source string) {
	if userId <= 0 {
		return
	}
	username = strings.TrimSpace(username)
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = username
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = UnbanSourceAdmin
	}
	if enabledAt <= 0 {
		enabledAt = time.Now().Unix()
	}
	queueTransactionalEmail(userId, EmailTemplateEventUserEnabled, map[string]string{
		"user_id":      fmt.Sprintf("%d", userId),
		"username":     username,
		"display_name": displayName,
		"enabled_at":   formatEmailTimestamp(enabledAt),
		"unban_source": source,
	})
}
