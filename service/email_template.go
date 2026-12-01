package service

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	xhtml "golang.org/x/net/html"
)

const (
	EmailTemplateEventVerification           = "auth.verify_code"
	EmailTemplateEventPasswordReset          = "auth.password_reset"
	EmailTemplateEventBalanceLow             = "balance.low"
	EmailTemplateEventTopUpSucceeded         = "balance.topup_succeeded"
	EmailTemplateEventSubscriptionBalanceLow = "subscription.balance_low"
	EmailTemplateEventSubscriptionResetQuota = "subscription.reset_quota"
	EmailTemplateEventSubscriptionSucceeded  = "subscription.succeeded"
	EmailTemplateEventSubscriptionExpired    = "subscription.expired"
	EmailTemplateEventUserDisabled           = "account.disabled"
	EmailTemplateEventUserEnabled            = "account.enabled"
	EmailTemplateEventAccountAutoBanned      = "account.auto_banned"
	EmailTemplateEventChannelAutoDisabled    = "channel.auto_disabled"
	EmailTemplateEventChannelAutoEnabled     = "channel.auto_enabled"
	EmailTemplateEventChannelQuotaCooldown   = "channel.quota_cooldown"
	EmailTemplateEventChannelTestResult      = "channel.test_result"
	EmailTemplateEventChannelModelUpdates    = "channel.model_updates"
	EmailTemplateEventGeneralNotification    = "notification.general"
	EmailTemplateEventSystemTest             = "system.test"

	emailTemplateSubjectMaxLength = 200
	emailTemplateHTMLMaxLength    = 50000
	emailOptionalURLAttribute     = "data-email-optional-url"
	emailOptionalValueAttribute   = "data-email-optional-value"
)

type EmailTemplateEventInfo struct {
	Event        string   `json:"event"`
	Placeholders []string `json:"placeholders"`
}

type EmailTemplateCatalog struct {
	Events  []EmailTemplateEventInfo `json:"events"`
	Locales []string                 `json:"locales"`
}

type EmailTemplate struct {
	Event        string   `json:"event"`
	Locale       string   `json:"locale"`
	Subject      string   `json:"subject"`
	HTML         string   `json:"html"`
	IsCustom     bool     `json:"is_custom"`
	UpdatedAt    int64    `json:"updated_at,omitempty"`
	Placeholders []string `json:"placeholders"`
}

type RenderedEmailTemplate struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

type storedEmailTemplate struct {
	Subject   string `json:"subject"`
	HTML      string `json:"html"`
	UpdatedAt int64  `json:"updated_at"`
}

type defaultEmailTemplate struct {
	Subject string
	HTML    string
}

var (
	emailTemplateWriteMutex       sync.Mutex
	emailTemplateTokenRegex       = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)
	emailTemplateBasePlaceholders = []string{"site_name", "site_url", "logo_url", "recipient_email", "provider", "sent_at", "current_year", "notification_settings_url"}
	emailTemplateEvents           = []EmailTemplateEventInfo{
		{Event: EmailTemplateEventVerification, Placeholders: emailTemplatePlaceholders("code", "valid_minutes", "verification_purpose")},
		{Event: EmailTemplateEventPasswordReset, Placeholders: emailTemplatePlaceholders("reset_url", "valid_minutes")},
		{Event: EmailTemplateEventBalanceLow, Placeholders: emailTemplatePlaceholders("user_id", "current_balance", "threshold", "recharge_url", "quota_status")},
		{Event: EmailTemplateEventTopUpSucceeded, Placeholders: emailTemplatePlaceholders("user_id", "order_no", "quota_added", "payment_amount", "payment_method", "payment_provider", "completed_at")},
		{Event: EmailTemplateEventSubscriptionBalanceLow, Placeholders: emailTemplatePlaceholders("user_id", "subscription_id", "subscription_name", "current_balance", "threshold", "recharge_url", "quota_status")},
		{Event: EmailTemplateEventSubscriptionResetQuota, Placeholders: emailTemplatePlaceholders("user_id", "subscription_id", "subscription_name", "current_balance", "threshold", "quota_status", "reset_period", "reset_at", "reset_in")},
		{Event: EmailTemplateEventSubscriptionSucceeded, Placeholders: emailTemplatePlaceholders("user_id", "subscription_id", "plan_id", "subscription_name", "amount_total", "start_at", "end_at", "next_reset_at", "reset_period", "payment_amount", "payment_method", "payment_provider", "subscription_source")},
		{Event: EmailTemplateEventSubscriptionExpired, Placeholders: emailTemplatePlaceholders("user_id", "subscription_id", "plan_id", "subscription_name", "expired_at", "subscription_source", "allow_wallet_overflow")},
		{Event: EmailTemplateEventUserDisabled, Placeholders: emailTemplatePlaceholders("user_id", "username", "display_name", "disable_reason", "disabled_at", "ban_type", "ban_duration", "unban_at")},
		{Event: EmailTemplateEventUserEnabled, Placeholders: emailTemplatePlaceholders("user_id", "username", "display_name", "enabled_at", "unban_source")},
		{Event: EmailTemplateEventAccountAutoBanned, Placeholders: emailTemplatePlaceholders("ban_type", "ban_duration", "unban_at", "appeal_hint")},
		{Event: EmailTemplateEventChannelAutoDisabled, Placeholders: emailTemplatePlaceholders("channel_id", "channel_name", "channel_type", "reason")},
		{Event: EmailTemplateEventChannelAutoEnabled, Placeholders: emailTemplatePlaceholders("channel_id", "channel_name", "channel_type")},
		{Event: EmailTemplateEventChannelQuotaCooldown, Placeholders: emailTemplatePlaceholders("channel_id", "channel_name", "channel_type", "reason", "cooldown_until")},
		{Event: EmailTemplateEventChannelTestResult, Placeholders: emailTemplatePlaceholders("test_mode", "tested_channels", "succeeded_channels", "failed_channels", "disabled_channels", "enabled_channels")},
		{Event: EmailTemplateEventChannelModelUpdates, Placeholders: emailTemplatePlaceholders("checked_channels", "changed_channels", "detected_add_models", "detected_remove_models", "auto_added_models", "failed_channels", "changed_channel_details", "added_model_samples", "removed_model_samples", "failed_channel_ids")},
		{Event: EmailTemplateEventGeneralNotification, Placeholders: emailTemplatePlaceholders("notification_type", "notification_title", "notification_content")},
		{Event: EmailTemplateEventSystemTest, Placeholders: emailTemplatePlaceholders()},
	}
	defaultEmailTemplates = buildDefaultEmailTemplates()
)

func emailTemplatePlaceholders(eventPlaceholders ...string) []string {
	placeholders := make([]string, 0, len(emailTemplateBasePlaceholders)+len(eventPlaceholders))
	placeholders = append(placeholders, emailTemplateBasePlaceholders...)
	return append(placeholders, eventPlaceholders...)
}

func GetEmailTemplateCatalog() EmailTemplateCatalog {
	events := make([]EmailTemplateEventInfo, len(emailTemplateEvents))
	for index, event := range emailTemplateEvents {
		events[index] = EmailTemplateEventInfo{
			Event:        event.Event,
			Placeholders: slices.Clone(event.Placeholders),
		}
	}
	return EmailTemplateCatalog{
		Events:  events,
		Locales: []string{i18n.LangZhCN, i18n.LangZhTW, i18n.LangEn},
	}
}

func NormalizeEmailTemplateLocale(locale string) string {
	normalized, err := resolveEmailTemplateLocale(locale)
	if err == nil {
		return normalized
	}
	normalized, err = resolveEmailTemplateLocale(common.GetDefaultEmailLanguage())
	if err == nil {
		return normalized
	}
	return i18n.DefaultLang
}

func resolveEmailTemplateLocale(locale string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(locale))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	compact := strings.ReplaceAll(normalized, "-", "")
	switch {
	case strings.HasPrefix(normalized, "en"):
		return i18n.LangEn, nil
	case strings.HasPrefix(compact, "zhtw"),
		strings.HasPrefix(compact, "zhhk"),
		strings.HasPrefix(compact, "zhmo"),
		strings.HasPrefix(compact, "zhhant"):
		return i18n.LangZhTW, nil
	case strings.HasPrefix(normalized, "zh"):
		return i18n.LangZhCN, nil
	default:
		return "", fmt.Errorf("unsupported email template locale: %s", locale)
	}
}

func getEmailTemplateEvent(event string) (EmailTemplateEventInfo, bool) {
	for _, item := range emailTemplateEvents {
		if item.Event == event {
			return item, true
		}
	}
	return EmailTemplateEventInfo{}, false
}

func emailTemplateOptionKey(event, locale string) string {
	return common.EmailNotificationTemplateOptionPrefix + event + "." + locale
}

func readEmailTemplateOverride(event, locale string) (storedEmailTemplate, bool) {
	common.OptionMapRWMutex.RLock()
	raw := strings.TrimSpace(common.OptionMap[emailTemplateOptionKey(event, locale)])
	common.OptionMapRWMutex.RUnlock()
	if raw == "" {
		return storedEmailTemplate{}, false
	}
	var stored storedEmailTemplate
	if err := common.UnmarshalJsonStr(raw, &stored); err != nil || stored.Subject == "" || stored.HTML == "" {
		common.SysLog(fmt.Sprintf("ignored invalid email template override for %s/%s", event, locale))
		return storedEmailTemplate{}, false
	}
	return stored, true
}

func GetEmailTemplate(event, locale string) (EmailTemplate, error) {
	eventInfo, ok := getEmailTemplateEvent(event)
	if !ok {
		return EmailTemplate{}, fmt.Errorf("unsupported email template event: %s", event)
	}
	normalizedLocale, err := resolveEmailTemplateLocale(locale)
	if err != nil {
		return EmailTemplate{}, err
	}
	defaultTemplate, ok := defaultEmailTemplates[event][normalizedLocale]
	if !ok {
		return EmailTemplate{}, errors.New("default email template not found")
	}
	result := EmailTemplate{
		Event:        event,
		Locale:       normalizedLocale,
		Subject:      defaultTemplate.Subject,
		HTML:         defaultTemplate.HTML,
		Placeholders: slices.Clone(eventInfo.Placeholders),
	}
	if stored, exists := readEmailTemplateOverride(event, normalizedLocale); exists {
		if err := ValidateEmailTemplate(event, stored.Subject, stored.HTML); err != nil {
			common.SysLog(fmt.Sprintf("ignored invalid email template override for %s/%s: %s", event, normalizedLocale, err.Error()))
		} else {
			result.Subject = stored.Subject
			result.HTML = stored.HTML
			result.IsCustom = true
			result.UpdatedAt = stored.UpdatedAt
		}
	}
	return result, nil
}

func SaveEmailTemplate(event, locale, subject, htmlContent string) (EmailTemplate, error) {
	normalizedLocale, err := resolveEmailTemplateLocale(locale)
	if err != nil {
		return EmailTemplate{}, err
	}
	if err := ValidateEmailTemplate(event, subject, htmlContent); err != nil {
		return EmailTemplate{}, err
	}
	stored := storedEmailTemplate{
		Subject:   strings.TrimSpace(subject),
		HTML:      strings.TrimSpace(htmlContent),
		UpdatedAt: time.Now().Unix(),
	}
	raw, err := common.Marshal(stored)
	if err != nil {
		return EmailTemplate{}, err
	}
	emailTemplateWriteMutex.Lock()
	defer emailTemplateWriteMutex.Unlock()
	if err := model.UpdateOption(emailTemplateOptionKey(event, normalizedLocale), string(raw)); err != nil {
		return EmailTemplate{}, err
	}
	return GetEmailTemplate(event, normalizedLocale)
}

func RestoreDefaultEmailTemplate(event, locale string) (EmailTemplate, error) {
	if _, ok := getEmailTemplateEvent(event); !ok {
		return EmailTemplate{}, fmt.Errorf("unsupported email template event: %s", event)
	}
	normalizedLocale, err := resolveEmailTemplateLocale(locale)
	if err != nil {
		return EmailTemplate{}, err
	}
	emailTemplateWriteMutex.Lock()
	defer emailTemplateWriteMutex.Unlock()
	if err := model.UpdateOption(emailTemplateOptionKey(event, normalizedLocale), ""); err != nil {
		return EmailTemplate{}, err
	}
	return GetEmailTemplate(event, normalizedLocale)
}

func ValidateEmailTemplate(event, subject, htmlContent string) error {
	eventInfo, ok := getEmailTemplateEvent(event)
	if !ok {
		return fmt.Errorf("unsupported email template event: %s", event)
	}
	if strings.TrimSpace(subject) == "" {
		return errors.New("email subject cannot be empty")
	}
	if utf8.RuneCountInString(subject) > emailTemplateSubjectMaxLength {
		return fmt.Errorf("email subject cannot exceed %d characters", emailTemplateSubjectMaxLength)
	}
	if strings.TrimSpace(htmlContent) == "" {
		return errors.New("email HTML cannot be empty")
	}
	if utf8.RuneCountInString(htmlContent) > emailTemplateHTMLMaxLength {
		return fmt.Errorf("email HTML cannot exceed %d characters", emailTemplateHTMLMaxLength)
	}
	allowed := make(map[string]struct{}, len(eventInfo.Placeholders))
	for _, placeholder := range eventInfo.Placeholders {
		allowed[placeholder] = struct{}{}
	}
	for _, source := range []string{subject, htmlContent} {
		for _, match := range emailTemplateTokenRegex.FindAllStringSubmatch(source, -1) {
			placeholder := strings.TrimSpace(match[1])
			if _, exists := allowed[placeholder]; !exists {
				return fmt.Errorf("unsupported placeholder: %s", placeholder)
			}
		}
	}
	return nil
}

func RenderEmailTemplate(template EmailTemplate, variables map[string]string) (RenderedEmailTemplate, error) {
	if err := ValidateEmailTemplate(template.Event, template.Subject, template.HTML); err != nil {
		return RenderedEmailTemplate{}, err
	}
	for key, value := range variables {
		if strings.HasSuffix(key, "_url") && value != "" {
			if err := validateRenderedEmailActionURL(value); err != nil {
				return RenderedEmailTemplate{}, fmt.Errorf("invalid %s: %w", key, err)
			}
		}
	}
	subject := renderEmailTemplateText(template.Subject, variables, false)
	subject = strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(subject))
	preparedHTML, err := prepareEmailTemplateHTML(template.HTML, variables)
	if err != nil {
		return RenderedEmailTemplate{}, err
	}
	return RenderedEmailTemplate{
		Subject: subject,
		HTML:    renderEmailTemplateText(preparedHTML, variables, true),
	}, nil
}

func renderEmailTemplateText(source string, variables map[string]string, escapeHTML bool) string {
	return emailTemplateTokenRegex.ReplaceAllStringFunc(source, func(token string) string {
		match := emailTemplateTokenRegex.FindStringSubmatch(token)
		if len(match) != 2 {
			return token
		}
		value := variables[strings.TrimSpace(match[1])]
		if escapeHTML {
			return html.EscapeString(value)
		}
		return value
	})
}

func prepareEmailTemplateHTML(source string, variables map[string]string) (string, error) {
	if !strings.Contains(source, emailOptionalURLAttribute) &&
		!strings.Contains(source, emailOptionalValueAttribute) &&
		!emailHTMLUsesUnavailableURL(source, variables) {
		return source, nil
	}
	document, err := xhtml.Parse(strings.NewReader(source))
	if err != nil {
		return "", fmt.Errorf("parse email HTML: %w", err)
	}
	sanitizeEmailTemplateChildren(document, variables)
	var output strings.Builder
	if err := xhtml.Render(&output, document); err != nil {
		return "", fmt.Errorf("render email HTML: %w", err)
	}
	return output.String(), nil
}

func emailHTMLUsesUnavailableURL(source string, variables map[string]string) bool {
	for _, match := range emailTemplateTokenRegex.FindAllStringSubmatch(source, -1) {
		key := strings.TrimSpace(match[1])
		if strings.HasSuffix(key, "_url") && strings.TrimSpace(variables[key]) == "" {
			return true
		}
	}
	return false
}

// emailOptionalValueMissing 判断可选值占位符是否为空或占位短横线，用于渲染时省略整块节点。
func emailOptionalValueMissing(source string, variables map[string]string) bool {
	matches := emailTemplateTokenRegex.FindAllStringSubmatch(source, -1)
	if len(matches) == 0 {
		val := strings.TrimSpace(source)
		return val == "" || val == "-"
	}
	for _, match := range matches {
		key := strings.TrimSpace(match[1])
		val := strings.TrimSpace(variables[key])
		if val == "" || val == "-" {
			return true
		}
	}
	return false
}

func sanitizeEmailTemplateChildren(parent *xhtml.Node, variables map[string]string) {
	for child := parent.FirstChild; child != nil; {
		next := child.NextSibling
		if sanitizeEmailTemplateNode(child, variables) {
			parent.RemoveChild(child)
		} else {
			sanitizeEmailTemplateChildren(child, variables)
		}
		child = next
	}
}

func sanitizeEmailTemplateNode(node *xhtml.Node, variables map[string]string) bool {
	if node.Type != xhtml.ElementNode {
		return false
	}

	removeOptionalNode := false
	attributes := node.Attr[:0]
	for _, attribute := range node.Attr {
		if attribute.Key == emailOptionalURLAttribute {
			if emailHTMLUsesUnavailableURL(attribute.Val, variables) {
				removeOptionalNode = true
			}
			continue
		}
		if attribute.Key == emailOptionalValueAttribute {
			if emailOptionalValueMissing(attribute.Val, variables) {
				removeOptionalNode = true
			}
			continue
		}
		attributes = append(attributes, attribute)
	}
	node.Attr = attributes
	if removeOptionalNode {
		return true
	}

	missingHref := false
	missingSource := false
	for _, attribute := range node.Attr {
		switch attribute.Key {
		case "href":
			missingHref = emailHTMLUsesUnavailableURL(attribute.Val, variables)
		case "src":
			missingSource = emailHTMLUsesUnavailableURL(attribute.Val, variables)
		}
	}
	if node.Data == "img" && missingSource {
		return true
	}
	if node.Data == "a" && missingHref {
		filtered := node.Attr[:0]
		for _, attribute := range node.Attr {
			if attribute.Key != "href" && attribute.Key != "target" && attribute.Key != "rel" {
				filtered = append(filtered, attribute)
			}
		}
		node.Attr = filtered
	}
	return false
}

func SendTemplatedEmail(event, locale, receiver string, variables map[string]string) error {
	rendered, err := renderTemplatedEmail(event, locale, receiver, variables)
	if err != nil {
		return err
	}
	logHTML := redactEmailLogContent(event, rendered.HTML, variables)
	return common.SendEmailWithLogContent(rendered.Subject, receiver, rendered.HTML, logHTML)
}

// redactEmailLogContent strips verification codes and password reset tokens
// from persisted email_logs HTML while preserving the delivered message body.
func redactEmailLogContent(event string, renderedHTML string, variables map[string]string) string {
	if event != EmailTemplateEventVerification && event != EmailTemplateEventPasswordReset {
		return renderedHTML
	}
	redacted := renderedHTML
	for _, key := range []string{"reset_url", "code"} {
		secret := strings.TrimSpace(variables[key])
		if secret == "" {
			continue
		}
		redacted = strings.ReplaceAll(redacted, html.EscapeString(secret), "[REDACTED]")
		redacted = strings.ReplaceAll(redacted, secret, "[REDACTED]")
	}
	return redacted
}

// renderTemplatedEmail 解析模板、补齐基础变量、按语言本地化枚举值并渲染，不发信。
func renderTemplatedEmail(event, locale, receiver string, variables map[string]string) (RenderedEmailTemplate, error) {
	template, err := GetEmailTemplate(event, NormalizeEmailTemplateLocale(locale))
	if err != nil {
		return RenderedEmailTemplate{}, err
	}
	values := make(map[string]string, len(variables)+len(emailTemplateBasePlaceholders))
	for key, value := range variables {
		values[key] = value
	}
	if strings.TrimSpace(values["site_name"]) == "" {
		values["site_name"] = currentEmailSiteName()
	}
	if strings.TrimSpace(values["site_url"]) == "" {
		values["site_url"] = currentEmailSiteURL()
	}
	if strings.TrimSpace(values["notification_settings_url"]) == "" {
		values["notification_settings_url"] = GetNotificationSettingsURL()
	}
	if strings.TrimSpace(values["recipient_email"]) == "" {
		values["recipient_email"] = strings.TrimSpace(receiver)
	}
	if strings.TrimSpace(values["provider"]) == "" {
		values["provider"] = strings.ToUpper(currentEmailProvider())
	}
	if strings.TrimSpace(values["sent_at"]) == "" {
		values["sent_at"] = time.Now().Format(time.RFC3339)
	}
	if strings.TrimSpace(values["current_year"]) == "" {
		values["current_year"] = fmt.Sprintf("%d", time.Now().Year())
	}
	if strings.TrimSpace(values["logo_url"]) == "" {
		values["logo_url"] = currentEmailLogoURL()
	}
	localizeEmailVariableValues(values, template.Locale)
	return RenderEmailTemplate(template, values)
}

func PreviewEmailTemplate(event, locale, subject, htmlContent string) (RenderedEmailTemplate, error) {
	template, err := GetEmailTemplate(event, locale)
	if err != nil {
		return RenderedEmailTemplate{}, err
	}
	template.Subject = subject
	template.HTML = htmlContent
	values := SampleEmailTemplateVariables(event)
	localizeEmailVariableValues(values, NormalizeEmailTemplateLocale(locale))
	return RenderEmailTemplate(template, values)
}

func SampleEmailTemplateVariables(event string) map[string]string {
	values := map[string]string{
		"site_name":                 currentEmailSiteName(),
		"site_url":                  currentEmailSiteURL(),
		"logo_url":                  currentEmailLogoURL(),
		"recipient_email":           "user@example.com",
		"provider":                  strings.ToUpper(currentEmailProvider()),
		"sent_at":                   time.Now().Format(time.RFC1123),
		"current_year":              fmt.Sprintf("%d", time.Now().Year()),
		"code":                      "482915",
		"valid_minutes":             fmt.Sprintf("%d", common.VerificationValidMinutes),
		"verification_purpose":      "register",
		"reset_url":                 "https://example.com/user/reset?token=preview",
		"user_id":                   "42",
		"current_balance":           "$4.20",
		"threshold":                 "$10.00",
		"recharge_url":              GetBalanceLowRechargeURL(),
		"notification_settings_url": GetNotificationSettingsURL(),
		"quota_status":              "running low",
		"subscription_id":           "108",
		"subscription_name":         "Pro",
		"plan_id":                   "12",
		"amount_total":              "$100.00",
		"start_at":                  time.Now().Format(time.RFC1123),
		"end_at":                    time.Now().AddDate(0, 1, 0).Format(time.RFC1123),
		"next_reset_at":             time.Now().Add(24 * time.Hour).Format(time.RFC1123),
		"reset_period":              "daily",
		"reset_at":                  time.Now().Add(2 * time.Hour).Format(time.RFC1123),
		"reset_in":                  "2 hours",
		"subscription_source":       "order",
		"expired_at":                time.Now().Format(time.RFC1123),
		"allow_wallet_overflow":     "yes",
		"order_no":                  "ORDER-20260721-001",
		"quota_added":               "$25.00",
		"payment_amount":            "25.00",
		"payment_method":            "card",
		"payment_provider":          "stripe",
		"completed_at":              time.Now().Format(time.RFC1123),
		"username":                  "example-user",
		"display_name":              "Example User",
		"disable_reason":            "Terms of service violation",
		"disabled_at":               time.Now().Format(time.RFC1123),
		"enabled_at":                time.Now().Format(time.RFC1123),
		"unban_source":              "admin",
		"channel_id":                "12",
		"channel_name":              "Primary OpenAI",
		"channel_type":              "1",
		"reason":                    "Upstream returned HTTP 429",
		"cooldown_until":            time.Now().Add(time.Hour).Format(time.RFC3339),
		"test_mode":                 "all",
		"tested_channels":           "24",
		"succeeded_channels":        "21",
		"failed_channels":           "3",
		"disabled_channels":         "2",
		"enabled_channels":          "1",
		"checked_channels":          "48",
		"changed_channels":          "4",
		"detected_add_models":       "7",
		"detected_remove_models":    "2",
		"auto_added_models":         "5",
		"changed_channel_details":   "Primary OpenAI (+2 / -1)\nBackup provider (+5 / -1)",
		"added_model_samples":       "gpt-5, gpt-5-mini, o3",
		"removed_model_samples":     "gpt-4-0314, text-davinci-003",
		"failed_channel_ids":        "18, 31, 44",
		"notification_type":         "system.notice",
		"notification_title":        "System notification",
		"notification_content":      "A system event requires your attention.",
		"ban_source":                "error_ban",
		"ban_reason":                "Repeated upstream authentication failures",
		"is_permanent":              "no",
		"ban_type":                  "Temporary",
		"ban_duration":              "4 小时",
		"banned_at":                 time.Now().Format(time.RFC1123),
		"unban_at":                  time.Now().Add(4 * time.Hour).Format(time.RFC1123),
		"offense_count":             "2",
		"tier_level":                "2",
		"tier_action":               "temp_ip_ban",
		"rule_id":                   "invalid_api_key",
		"rule_name":                 "Invalid API key",
		"error_sample":              "status_code=401, invalid_api_key: incorrect api key provided",
		"triggered_models":          "gpt-5, claude-3-5-sonnet",
		"trigger_ip":                "203.0.113.42",
		"appeal_hint":               "如认为误封，请联系管理员。",
	}
	return values
}

func ValidateEmailActionURL(rawURL string) error {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("URL must use http or https")
	}
	return nil
}

func validateRenderedEmailActionURL(rawURL string) error {
	if strings.HasPrefix(strings.TrimSpace(rawURL), "/") {
		return nil
	}
	return ValidateEmailActionURL(rawURL)
}

func IsBalanceLowNotificationEnabled() bool {
	common.OptionMapRWMutex.RLock()
	value, exists := common.OptionMap[common.BalanceLowNotifyEnabledOptionKey]
	common.OptionMapRWMutex.RUnlock()
	return !exists || strings.TrimSpace(value) != "false"
}

func GetBalanceLowRechargeURL() string {
	if strings.TrimSpace(system_setting.ServerAddress) == "" {
		return ""
	}
	rechargeURL := PaymentReturnURL("/console/topup")
	if ValidateEmailActionURL(rechargeURL) != nil {
		return ""
	}
	return rechargeURL
}

// GetNotificationSettingsURL 返回通知设置页地址，按当前主题区分新旧前端路径（/profile 或 /console/personal）。
func GetNotificationSettingsURL() string {
	if strings.TrimSpace(system_setting.ServerAddress) == "" {
		return ""
	}
	settingsURL := PaymentReturnURL("/console/personal")
	if ValidateEmailActionURL(settingsURL) != nil {
		return ""
	}
	return settingsURL
}

func currentEmailSiteName() string {
	if siteName := strings.TrimSpace(common.SystemName); siteName != "" {
		return siteName
	}
	return "New API"
}

func currentEmailSiteURL() string {
	configured := strings.TrimSpace(system_setting.ServerAddress)
	if configured == "" || ValidateEmailActionURL(configured) != nil {
		return ""
	}
	return strings.TrimRight(configured, "/")
}

func currentEmailProvider() string {
	if provider := strings.TrimSpace(common.EmailProvider); provider != "" {
		return provider
	}
	return "smtp"
}

func currentEmailLogoURL() string {
	configured := strings.TrimSpace(common.Logo)
	if configured == "" {
		return ""
	}
	if ValidateEmailActionURL(configured) == nil {
		return configured
	}
	parsed, err := url.Parse(configured)
	siteURL := currentEmailSiteURL()
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || siteURL == "" || strings.HasPrefix(configured, "//") {
		return ""
	}
	logoURL := siteURL + "/" + strings.TrimLeft(configured, "/")
	if ValidateEmailActionURL(logoURL) != nil {
		return ""
	}
	return logoURL
}

func buildDefaultEmailTemplates() map[string]map[string]defaultEmailTemplate {
	return map[string]map[string]defaultEmailTemplate{
		EmailTemplateEventVerification: {
			i18n.LangEn: {
				Subject: "[{{ site_name }}] Verify your email",
				HTML: emailHTMLLayout("Verify your email", "Use the verification code below to continue with {{ site_name }}.", `<div style="margin:24px 0;padding:18px 20px;border:1px solid #dce3ea;border-radius:8px;background:#f6f8fa;text-align:center;font-size:30px;font-weight:700;letter-spacing:6px;color:#111827;">{{ code }}</div>
<p style="margin:0;color:#667085;font-size:14px;line-height:22px;">This code expires in {{ valid_minutes }} minutes. If you did not request it, you can safely ignore this email.</p>`),
			},
			i18n.LangZhCN: {
				Subject: "[{{ site_name }}] 邮箱验证码",
				HTML: emailHTMLLayout("验证您的邮箱", "请使用以下验证码继续访问 {{ site_name }}。", `<div style="margin:24px 0;padding:18px 20px;border:1px solid #dce3ea;border-radius:8px;background:#f6f8fa;text-align:center;font-size:30px;font-weight:700;letter-spacing:6px;color:#111827;">{{ code }}</div>
<p style="margin:0;color:#667085;font-size:14px;line-height:22px;">验证码将在 {{ valid_minutes }} 分钟后失效。如非本人操作，请忽略本邮件。</p>`),
			},
			i18n.LangZhTW: {
				Subject: "[{{ site_name }}] 電子郵件驗證碼",
				HTML: emailHTMLLayout("驗證您的電子郵件", "請使用以下驗證碼繼續存取 {{ site_name }}。", `<div style="margin:24px 0;padding:18px 20px;border:1px solid #dce3ea;border-radius:8px;background:#f6f8fa;text-align:center;font-size:30px;font-weight:700;letter-spacing:6px;color:#111827;">{{ code }}</div>
<p style="margin:0;color:#667085;font-size:14px;line-height:22px;">驗證碼將在 {{ valid_minutes }} 分鐘後失效。如非本人操作，請忽略本郵件。</p>`),
			},
		},
		EmailTemplateEventPasswordReset: {
			i18n.LangEn: {
				Subject: "[{{ site_name }}] Reset your password",
				HTML:    emailHTMLLayout("Reset your password", "A password reset was requested for your {{ site_name }} account.", emailActionButton("Reset password", "{{ reset_url }}")+"\n"+`<p style="margin:20px 0 0;color:#667085;font-size:14px;line-height:22px;">This link expires in {{ valid_minutes }} minutes. If you did not request a reset, you can ignore this email.</p>`),
			},
			i18n.LangZhCN: {
				Subject: "[{{ site_name }}] 重置密码",
				HTML:    emailHTMLLayout("重置您的密码", "我们收到了您的 {{ site_name }} 账号密码重置请求。", emailActionButton("重置密码", "{{ reset_url }}")+"\n"+`<p style="margin:20px 0 0;color:#667085;font-size:14px;line-height:22px;">链接将在 {{ valid_minutes }} 分钟后失效。如非本人操作，请忽略本邮件。</p>`),
			},
			i18n.LangZhTW: {
				Subject: "[{{ site_name }}] 重設密碼",
				HTML:    emailHTMLLayout("重設您的密碼", "我們收到了您的 {{ site_name }} 帳號密碼重設請求。", emailActionButton("重設密碼", "{{ reset_url }}")+"\n"+`<p style="margin:20px 0 0;color:#667085;font-size:14px;line-height:22px;">連結將在 {{ valid_minutes }} 分鐘後失效。如非本人操作，請忽略本郵件。</p>`),
			},
		},
		EmailTemplateEventBalanceLow:             withOptOutHint(buildBalanceLowTemplates(false)),
		EmailTemplateEventTopUpSucceeded:         withOptOutHint(buildTopUpSucceededTemplates()),
		EmailTemplateEventSubscriptionBalanceLow: withOptOutHint(buildBalanceLowTemplates(true)),
		EmailTemplateEventSubscriptionResetQuota: withOptOutHint(buildSubscriptionResetQuotaTemplates()),
		EmailTemplateEventSubscriptionSucceeded:  withOptOutHint(buildSubscriptionSucceededTemplates()),
		EmailTemplateEventSubscriptionExpired:    withOptOutHint(buildSubscriptionExpiredTemplates()),
		EmailTemplateEventUserDisabled:           withOptOutHint(buildUserDisabledTemplates()),
		EmailTemplateEventUserEnabled:            withOptOutHint(buildUserEnabledTemplates()),
		EmailTemplateEventAccountAutoBanned:      withOptOutHint(buildAccountAutoBannedTemplates()),
		EmailTemplateEventChannelAutoDisabled:    withOptOutHint(buildChannelAutoDisabledTemplates()),
		EmailTemplateEventChannelAutoEnabled:     withOptOutHint(buildChannelAutoEnabledTemplates()),
		EmailTemplateEventChannelQuotaCooldown:   withOptOutHint(buildChannelQuotaCooldownTemplates()),
		EmailTemplateEventChannelTestResult:      withOptOutHint(buildChannelTestResultTemplates()),
		EmailTemplateEventChannelModelUpdates:    withOptOutHint(buildChannelModelUpdateTemplates()),
		EmailTemplateEventGeneralNotification:    withOptOutHint(buildGeneralNotificationTemplates()),
		EmailTemplateEventSystemTest: {
			i18n.LangEn: {
				Subject: "[{{ site_name }}] Test email",
				HTML:    emailHTMLLayout("Email delivery is working", "{{ site_name }} successfully sent this message through {{ provider }}.", `<div style="margin-top:24px;padding:16px;border-left:3px solid #16a34a;background:#f0fdf4;color:#166534;font-size:14px;line-height:22px;">Sent at {{ sent_at }}</div>`),
			},
			i18n.LangZhCN: {
				Subject: "[{{ site_name }}] 测试邮件",
				HTML:    emailHTMLLayout("邮件发送正常", "{{ site_name }} 已成功通过 {{ provider }} 发送此邮件。", `<div style="margin-top:24px;padding:16px;border-left:3px solid #16a34a;background:#f0fdf4;color:#166534;font-size:14px;line-height:22px;">发送时间：{{ sent_at }}</div>`),
			},
			i18n.LangZhTW: {
				Subject: "[{{ site_name }}] 測試郵件",
				HTML:    emailHTMLLayout("郵件傳送正常", "{{ site_name }} 已成功透過 {{ provider }} 傳送此郵件。", `<div style="margin-top:24px;padding:16px;border-left:3px solid #16a34a;background:#f0fdf4;color:#166534;font-size:14px;line-height:22px;">傳送時間：{{ sent_at }}</div>`),
			},
		},
	}
}

func buildChannelAutoDisabledTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Channel {{ channel_name }} (#{{ channel_id }}) was disabled",
			HTML: emailHTMLLayout("Channel automatically disabled", "Automated monitoring disabled a channel after detecting an error.", emailDetailTable(
				"Channel", "{{ channel_name }} (#{{ channel_id }})",
				"Channel type", "{{ channel_type }}",
				"Reason", "{{ reason }}",
				"Time", "{{ sent_at }}",
			)),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 通道 {{ channel_name }}（#{{ channel_id }}）已自动禁用",
			HTML: emailHTMLLayout("通道已自动禁用", "自动监控检测到错误后禁用了一个通道。", emailDetailTable(
				"通道", "{{ channel_name }}（#{{ channel_id }}）",
				"通道类型", "{{ channel_type }}",
				"原因", "{{ reason }}",
				"时间", "{{ sent_at }}",
			)),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 通道 {{ channel_name }}（#{{ channel_id }}）已自動停用",
			HTML: emailHTMLLayout("通道已自動停用", "自動監控偵測到錯誤後停用了一個通道。", emailDetailTable(
				"通道", "{{ channel_name }}（#{{ channel_id }}）",
				"通道類型", "{{ channel_type }}",
				"原因", "{{ reason }}",
				"時間", "{{ sent_at }}",
			)),
		},
	}
}

func buildChannelAutoEnabledTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Channel {{ channel_name }} (#{{ channel_id }}) recovered",
			HTML: emailHTMLLayout("Channel automatically restored", "A previously disabled channel passed its health check and was enabled again.", emailDetailTable(
				"Channel", "{{ channel_name }} (#{{ channel_id }})",
				"Channel type", "{{ channel_type }}",
				"Time", "{{ sent_at }}",
			)),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 通道 {{ channel_name }}（#{{ channel_id }}）已自动恢复",
			HTML: emailHTMLLayout("通道已自动恢复", "此前禁用的通道已通过健康检查并重新启用。", emailDetailTable(
				"通道", "{{ channel_name }}（#{{ channel_id }}）",
				"通道类型", "{{ channel_type }}",
				"时间", "{{ sent_at }}",
			)),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 通道 {{ channel_name }}（#{{ channel_id }}）已自動恢復",
			HTML: emailHTMLLayout("通道已自動恢復", "先前停用的通道已通過健康檢查並重新啟用。", emailDetailTable(
				"通道", "{{ channel_name }}（#{{ channel_id }}）",
				"通道類型", "{{ channel_type }}",
				"時間", "{{ sent_at }}",
			)),
		},
	}
}

func buildChannelQuotaCooldownTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Channel {{ channel_name }} (#{{ channel_id }}) entered quota cooldown",
			HTML: emailHTMLLayout("Channel quota cooldown", "A channel was temporarily rate-limited because its upstream plan quota was exhausted.", emailDetailTable(
				"Channel", "{{ channel_name }} (#{{ channel_id }})",
				"Channel type", "{{ channel_type }}",
				"Available again at", "{{ cooldown_until }}",
				"Reason", "{{ reason }}",
			)),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 通道 {{ channel_name }}（#{{ channel_id }}）进入额度冷却",
			HTML: emailHTMLLayout("通道进入额度冷却", "上游套餐额度耗尽，该通道已被临时限流。", emailDetailTable(
				"通道", "{{ channel_name }}（#{{ channel_id }}）",
				"通道类型", "{{ channel_type }}",
				"预计恢复时间", "{{ cooldown_until }}",
				"原因", "{{ reason }}",
			)),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 通道 {{ channel_name }}（#{{ channel_id }}）進入額度冷卻",
			HTML: emailHTMLLayout("通道進入額度冷卻", "上游方案額度耗盡，該通道已被暫時限流。", emailDetailTable(
				"通道", "{{ channel_name }}（#{{ channel_id }}）",
				"通道類型", "{{ channel_type }}",
				"預計恢復時間", "{{ cooldown_until }}",
				"原因", "{{ reason }}",
			)),
		},
	}
}

func buildChannelTestResultTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Channel test completed: {{ succeeded_channels }}/{{ tested_channels }} passed",
			HTML: emailHTMLLayout("Channel test completed", "The scheduled or manually triggered channel health check has finished.", emailDetailTable(
				"Mode", "{{ test_mode }}",
				"Tested", "{{ tested_channels }}",
				"Succeeded", "{{ succeeded_channels }}",
				"Failed", "{{ failed_channels }}",
				"Automatically disabled", "{{ disabled_channels }}",
				"Automatically restored", "{{ enabled_channels }}",
			)),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 通道测试完成：{{ succeeded_channels }}/{{ tested_channels }} 通过",
			HTML: emailHTMLLayout("通道测试已完成", "定时或手动触发的通道健康检查已经结束。", emailDetailTable(
				"测试模式", "{{ test_mode }}",
				"已测试", "{{ tested_channels }}",
				"成功", "{{ succeeded_channels }}",
				"失败", "{{ failed_channels }}",
				"自动禁用", "{{ disabled_channels }}",
				"自动恢复", "{{ enabled_channels }}",
			)),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 通道測試完成：{{ succeeded_channels }}/{{ tested_channels }} 通過",
			HTML: emailHTMLLayout("通道測試已完成", "定時或手動觸發的通道健康檢查已經結束。", emailDetailTable(
				"測試模式", "{{ test_mode }}",
				"已測試", "{{ tested_channels }}",
				"成功", "{{ succeeded_channels }}",
				"失敗", "{{ failed_channels }}",
				"自動停用", "{{ disabled_channels }}",
				"自動恢復", "{{ enabled_channels }}",
			)),
		},
	}
}

func buildChannelModelUpdateTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Upstream model inspection found {{ changed_channels }} changed channels",
			HTML: emailHTMLLayout("Upstream model inspection", "The latest inspection found model changes or channel failures that may need review.", emailDetailTable(
				"Checked channels", "{{ checked_channels }}",
				"Changed channels", "{{ changed_channels }}",
				"Models added / removed", "{{ detected_add_models }} / {{ detected_remove_models }}",
				"Models automatically added", "{{ auto_added_models }}",
				"Failed channels", "{{ failed_channels }}",
				"Changed channel details", "{{ changed_channel_details }}",
				"Added model samples", "{{ added_model_samples }}",
				"Removed model samples", "{{ removed_model_samples }}",
				"Failed channel IDs", "{{ failed_channel_ids }}",
			)),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 上游模型巡检发现 {{ changed_channels }} 个通道有变更",
			HTML: emailHTMLLayout("上游模型巡检", "本次巡检发现模型变更或通道失败，请及时检查。", emailDetailTable(
				"检查通道", "{{ checked_channels }}",
				"变更通道", "{{ changed_channels }}",
				"新增 / 删除模型", "{{ detected_add_models }} / {{ detected_remove_models }}",
				"自动新增模型", "{{ auto_added_models }}",
				"失败通道", "{{ failed_channels }}",
				"变更通道明细", "{{ changed_channel_details }}",
				"新增模型示例", "{{ added_model_samples }}",
				"删除模型示例", "{{ removed_model_samples }}",
				"失败通道 ID", "{{ failed_channel_ids }}",
			)),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 上游模型巡檢發現 {{ changed_channels }} 個通道有變更",
			HTML: emailHTMLLayout("上游模型巡檢", "本次巡檢發現模型變更或通道失敗，請及時檢查。", emailDetailTable(
				"檢查通道", "{{ checked_channels }}",
				"變更通道", "{{ changed_channels }}",
				"新增 / 刪除模型", "{{ detected_add_models }} / {{ detected_remove_models }}",
				"自動新增模型", "{{ auto_added_models }}",
				"失敗通道", "{{ failed_channels }}",
				"變更通道明細", "{{ changed_channel_details }}",
				"新增模型範例", "{{ added_model_samples }}",
				"刪除模型範例", "{{ removed_model_samples }}",
				"失敗通道 ID", "{{ failed_channel_ids }}",
			)),
		},
	}
}

func buildGeneralNotificationTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] {{ notification_title }}",
			HTML:    emailHTMLLayout("{{ notification_title }}", "Notification type: {{ notification_type }}", emailTextPanel("{{ notification_content }}")),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] {{ notification_title }}",
			HTML:    emailHTMLLayout("{{ notification_title }}", "通知类型：{{ notification_type }}", emailTextPanel("{{ notification_content }}")),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] {{ notification_title }}",
			HTML:    emailHTMLLayout("{{ notification_title }}", "通知類型：{{ notification_type }}", emailTextPanel("{{ notification_content }}")),
		},
	}
}

func buildBalanceLowTemplates(subscription bool) map[string]defaultEmailTemplate {
	nameEN := "balance"
	nameZhCN := "余额"
	nameZhTW := "餘額"
	if subscription {
		nameEN = "{{ subscription_name }} subscription balance"
		nameZhCN = "{{ subscription_name }} 订阅额度"
		nameZhTW = "{{ subscription_name }} 訂閱額度"
	}
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Your " + nameEN + " is {{ quota_status }}",
			HTML:    emailHTMLLayout("Your "+nameEN+" is {{ quota_status }}", "Your current balance is {{ current_balance }}. The configured reminder threshold is {{ threshold }}.", emailActionButton("Recharge now", "{{ recharge_url }}")+"\n"+`<p style="margin:20px 0 0;color:#667085;font-size:14px;line-height:22px;">Recharge to avoid an interruption to your service.</p>`),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 您的" + nameZhCN + "{{ quota_status }}",
			HTML:    emailHTMLLayout("您的"+nameZhCN+"{{ quota_status }}", "当前余额为 {{ current_balance }}，提醒阈值为 {{ threshold }}。", emailActionButton("立即充值", "{{ recharge_url }}")+"\n"+`<p style="margin:20px 0 0;color:#667085;font-size:14px;line-height:22px;">请补充余额，避免服务中断。</p>`),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 您的" + nameZhTW + "{{ quota_status }}",
			HTML:    emailHTMLLayout("您的"+nameZhTW+"{{ quota_status }}", "目前餘額為 {{ current_balance }}，提醒門檻為 {{ threshold }}。", emailActionButton("立即儲值", "{{ recharge_url }}")+"\n"+`<p style="margin:20px 0 0;color:#667085;font-size:14px;line-height:22px;">請補充餘額，避免服務中斷。</p>`),
		},
	}
}

func buildSubscriptionResetQuotaTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] {{ subscription_name }} plan quota is {{ quota_status }}",
			HTML: emailHTMLLayout("Plan quota is {{ quota_status }}", "This plan's quota will recover automatically; no wallet recharge is required for the reset.", emailDetailTable(
				"Plan", "{{ subscription_name }} (#{{ subscription_id }})",
				"Current quota", "{{ current_balance }}",
				"Reminder threshold", "{{ threshold }}",
				"Reset period", "{{ reset_period }}",
				"Available again at", "{{ reset_at }}",
				"Time remaining", "{{ reset_in }}",
			)),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] {{ subscription_name }} 套餐额度{{ quota_status }}",
			HTML: emailHTMLLayout("套餐周期额度{{ quota_status }}", "该套餐额度会按周期自动恢复，无需为本次恢复充值钱包。", emailDetailTable(
				"套餐", "{{ subscription_name }}（#{{ subscription_id }}）",
				"当前额度", "{{ current_balance }}",
				"提醒阈值", "{{ threshold }}",
				"重置周期", "{{ reset_period }}",
				"预计恢复时间", "{{ reset_at }}",
				"距离恢复", "{{ reset_in }}",
			)),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] {{ subscription_name }} 方案額度{{ quota_status }}",
			HTML: emailHTMLLayout("方案週期額度{{ quota_status }}", "該方案額度會依週期自動恢復，無需為本次恢復儲值錢包。", emailDetailTable(
				"方案", "{{ subscription_name }}（#{{ subscription_id }}）",
				"目前額度", "{{ current_balance }}",
				"提醒門檻", "{{ threshold }}",
				"重置週期", "{{ reset_period }}",
				"預計恢復時間", "{{ reset_at }}",
				"距離恢復", "{{ reset_in }}",
			)),
		},
	}
}

func buildSubscriptionSucceededTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] {{ subscription_name }} subscription activated",
			HTML: emailHTMLLayout("Subscription activated", "Your paid subscription is ready to use.", emailDetailTable(
				"Plan", "{{ subscription_name }} (#{{ plan_id }})",
				"Subscription ID", "{{ subscription_id }}",
				"Quota", "{{ amount_total }}",
				"Starts", "{{ start_at }}",
				"Ends", "{{ end_at }}",
				"Next quota reset", "{{ next_reset_at }}",
				"Reset period", "{{ reset_period }}",
				"Paid", "{{ payment_amount }} via {{ payment_method }} / {{ payment_provider }}",
			)),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] {{ subscription_name }} 订阅已开通",
			HTML: emailHTMLLayout("订阅开通成功", "您的付费订阅已经生效。", emailDetailTable(
				"套餐", "{{ subscription_name }}（#{{ plan_id }}）",
				"订阅 ID", "{{ subscription_id }}",
				"套餐额度", "{{ amount_total }}",
				"开始时间", "{{ start_at }}",
				"到期时间", "{{ end_at }}",
				"下次额度重置", "{{ next_reset_at }}",
				"重置周期", "{{ reset_period }}",
				"支付信息", "{{ payment_amount }}，{{ payment_method }} / {{ payment_provider }}",
			)),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] {{ subscription_name }} 訂閱已開通",
			HTML: emailHTMLLayout("訂閱開通成功", "您的付費訂閱已經生效。", emailDetailTable(
				"方案", "{{ subscription_name }}（#{{ plan_id }}）",
				"訂閱 ID", "{{ subscription_id }}",
				"方案額度", "{{ amount_total }}",
				"開始時間", "{{ start_at }}",
				"到期時間", "{{ end_at }}",
				"下次額度重置", "{{ next_reset_at }}",
				"重置週期", "{{ reset_period }}",
				"付款資訊", "{{ payment_amount }}，{{ payment_method }} / {{ payment_provider }}",
			)),
		},
	}
}

func buildSubscriptionExpiredTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] {{ subscription_name }} subscription expired",
			HTML: emailHTMLLayout("Subscription expired", "Your subscription is no longer active.", emailDetailTable(
				"Plan", "{{ subscription_name }} (#{{ plan_id }})",
				"Subscription ID", "{{ subscription_id }}",
				"Expired at", "{{ expired_at }}",
				"Source", "{{ subscription_source }}",
				"Wallet fallback", "{{ allow_wallet_overflow }}",
			)),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] {{ subscription_name }} 订阅已到期",
			HTML: emailHTMLLayout("订阅已到期", "该订阅已停止生效。", emailDetailTable(
				"套餐", "{{ subscription_name }}（#{{ plan_id }}）",
				"订阅 ID", "{{ subscription_id }}",
				"到期时间", "{{ expired_at }}",
				"订阅来源", "{{ subscription_source }}",
				"允许钱包接续", "{{ allow_wallet_overflow }}",
			)),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] {{ subscription_name }} 訂閱已到期",
			HTML: emailHTMLLayout("訂閱已到期", "該訂閱已停止生效。", emailDetailTable(
				"方案", "{{ subscription_name }}（#{{ plan_id }}）",
				"訂閱 ID", "{{ subscription_id }}",
				"到期時間", "{{ expired_at }}",
				"訂閱來源", "{{ subscription_source }}",
				"允許錢包接續", "{{ allow_wallet_overflow }}",
			)),
		},
	}
}

func buildTopUpSucceededTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Wallet top-up completed",
			HTML: emailHTMLLayout("Top-up completed", "Funds were added to your wallet successfully.", emailDetailTable(
				"Order", "{{ order_no }}",
				"Quota added", "{{ quota_added }}",
				"Payment amount", "{{ payment_amount }}",
				"Payment", "{{ payment_method }} / {{ payment_provider }}",
				"Completed at", "{{ completed_at }}",
			)),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 钱包充值成功",
			HTML: emailHTMLLayout("充值到账", "充值额度已成功加入您的钱包。", emailDetailTable(
				"订单号", "{{ order_no }}",
				"到账额度", "{{ quota_added }}",
				"支付金额", "{{ payment_amount }}",
				"支付方式", "{{ payment_method }} / {{ payment_provider }}",
				"到账时间", "{{ completed_at }}",
			)),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 錢包儲值成功",
			HTML: emailHTMLLayout("儲值到帳", "儲值額度已成功加入您的錢包。", emailDetailTable(
				"訂單號", "{{ order_no }}",
				"到帳額度", "{{ quota_added }}",
				"付款金額", "{{ payment_amount }}",
				"付款方式", "{{ payment_method }} / {{ payment_provider }}",
				"到帳時間", "{{ completed_at }}",
			)),
		},
	}
}

func buildUserDisabledTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Your account was disabled",
			HTML: emailHTMLLayoutWithBadge(
				emailStatusBadge("{{ ban_type }}", "#fef2f2", "#fecaca", "#b91c1c", "{{ ban_type }}"),
				"Account disabled",
				"Your account {{ display_name }} currently cannot access {{ site_name }}.",
				emailCalloutPanel("Reason", "{{ disable_reason }}", "#fee2e2", "#dc2626", "#fef2f2", "#991b1b", "#1f2937", "{{ disable_reason }}")+"\n"+
					emailDetailTableRows(
						emailDetailRow{Label: "Account", Value: "{{ display_name }} ({{ username }}, #{{ user_id }})"},
						emailDetailRow{Label: "Duration", Value: "{{ ban_duration }}", OptionalValue: "{{ ban_duration }}"},
						emailDetailRow{Label: "Disabled at", Value: "{{ disabled_at }}"},
						emailDetailRow{Label: "Available again at", Value: "{{ unban_at }}", OptionalValue: "{{ unban_at }}"},
					)+"\n"+
					`<p style="margin:20px 0 0;color:#667085;font-size:13px;line-height:20px;">If you have questions about this action, please contact the site administrator.</p>`,
			),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 您的账号已被封禁",
			HTML: emailHTMLLayoutWithBadge(
				emailStatusBadge("{{ ban_type }}", "#fef2f2", "#fecaca", "#b91c1c", "{{ ban_type }}"),
				"账号已被封禁",
				"您的账号 {{ display_name }} 当前已暂停访问 {{ site_name }}。",
				emailCalloutPanel("封禁理由", "{{ disable_reason }}", "#fee2e2", "#dc2626", "#fef2f2", "#991b1b", "#1f2937", "{{ disable_reason }}")+"\n"+
					emailDetailTableRows(
						emailDetailRow{Label: "账号", Value: "{{ display_name }}（{{ username }}，#{{ user_id }}）"},
						emailDetailRow{Label: "封禁时长", Value: "{{ ban_duration }}", OptionalValue: "{{ ban_duration }}"},
						emailDetailRow{Label: "封禁时间", Value: "{{ disabled_at }}"},
						emailDetailRow{Label: "预计自动解封", Value: "{{ unban_at }}", OptionalValue: "{{ unban_at }}"},
					)+"\n"+
					`<p style="margin:20px 0 0;color:#667085;font-size:13px;line-height:20px;">如对本次处理有疑问，请联系站点管理员。</p>`,
			),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 您的帳號已被停用",
			HTML: emailHTMLLayoutWithBadge(
				emailStatusBadge("{{ ban_type }}", "#fef2f2", "#fecaca", "#b91c1c", "{{ ban_type }}"),
				"帳號已被停用",
				"您的帳號 {{ display_name }} 目前已暫停存取 {{ site_name }}。",
				emailCalloutPanel("停用理由", "{{ disable_reason }}", "#fee2e2", "#dc2626", "#fef2f2", "#991b1b", "#1f2937", "{{ disable_reason }}")+"\n"+
					emailDetailTableRows(
						emailDetailRow{Label: "帳號", Value: "{{ display_name }}（{{ username }}，#{{ user_id }}）"},
						emailDetailRow{Label: "停用時長", Value: "{{ ban_duration }}", OptionalValue: "{{ ban_duration }}"},
						emailDetailRow{Label: "停用時間", Value: "{{ disabled_at }}"},
						emailDetailRow{Label: "預計自動恢復", Value: "{{ unban_at }}", OptionalValue: "{{ unban_at }}"},
					)+"\n"+
					`<p style="margin:20px 0 0;color:#667085;font-size:13px;line-height:20px;">如對本次處理有疑問，請聯絡站點管理員。</p>`,
			),
		},
	}
}

func buildUserEnabledTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Your account has been restored",
			HTML: emailHTMLLayoutWithBadge(
				emailStatusBadge("Restored", "#f0fdf4", "#bbf7d0", "#15803d", ""),
				"Account restored",
				"Your account {{ display_name }} is active again and ready to use on {{ site_name }}.",
				emailCalloutPanel("Access restored", "Your login access and existing valid API tokens have been restored. Please follow site guidelines to avoid future restrictions.", "#dcfce7", "#16a34a", "#f0fdf4", "#166534", "#14532d", "")+"\n"+
					emailDetailTableRows(
						emailDetailRow{Label: "Account", Value: "{{ display_name }} ({{ username }}, #{{ user_id }})"},
						emailDetailRow{Label: "Restore method", Value: "{{ unban_source }}"},
						emailDetailRow{Label: "Restored at", Value: "{{ enabled_at }}"},
					)+"\n"+
					emailActionButton("Go to {{ site_name }}", "{{ site_url }}"),
			),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 您的账号已解封",
			HTML: emailHTMLLayoutWithBadge(
				emailStatusBadge("已恢复正常", "#f0fdf4", "#bbf7d0", "#15803d", ""),
				"账号已解封",
				"您的账号 {{ display_name }} 已恢复正常访问，现在可以继续使用 {{ site_name }}。",
				emailCalloutPanel("访问权限已恢复", "您的账号登录及原有可用令牌均已恢复正常，请规范使用，避免再次触发限制。", "#dcfce7", "#16a34a", "#f0fdf4", "#166534", "#14532d", "")+"\n"+
					emailDetailTableRows(
						emailDetailRow{Label: "账号", Value: "{{ display_name }}（{{ username }}，#{{ user_id }}）"},
						emailDetailRow{Label: "解封方式", Value: "{{ unban_source }}"},
						emailDetailRow{Label: "解封时间", Value: "{{ enabled_at }}"},
					)+"\n"+
					emailActionButton("前往 {{ site_name }}", "{{ site_url }}"),
			),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 您的帳號已恢復使用",
			HTML: emailHTMLLayoutWithBadge(
				emailStatusBadge("已恢復正常", "#f0fdf4", "#bbf7d0", "#15803d", ""),
				"帳號已恢復使用",
				"您的帳號 {{ display_name }} 已恢復正常存取，現在可以繼續使用 {{ site_name }}。",
				emailCalloutPanel("存取權限已恢復", "您的帳號登入及原有可用權杖均已恢復正常，請依規範使用，避免再次觸發限制。", "#dcfce7", "#16a34a", "#f0fdf4", "#166534", "#14532d", "")+"\n"+
					emailDetailTableRows(
						emailDetailRow{Label: "帳號", Value: "{{ display_name }}（{{ username }}，#{{ user_id }}）"},
						emailDetailRow{Label: "恢復方式", Value: "{{ unban_source }}"},
						emailDetailRow{Label: "恢復時間", Value: "{{ enabled_at }}"},
					)+"\n"+
					emailActionButton("前往 {{ site_name }}", "{{ site_url }}"),
			),
		},
	}
}

func buildAccountAutoBannedTemplates() map[string]defaultEmailTemplate {
	return map[string]defaultEmailTemplate{
		i18n.LangEn: {
			Subject: "[{{ site_name }}] Account access restriction notice",
			HTML: emailHTMLLayoutWithBadge(
				emailStatusBadge("{{ ban_type }}", "#fef2f2", "#fecaca", "#b91c1c", "{{ ban_type }}"),
				"Account access restricted",
				"Access to your account on {{ site_name }} is currently restricted.",
				emailDetailTableRows(
					emailDetailRow{Label: "Duration", Value: "{{ ban_duration }}"},
					emailDetailRow{Label: "Expected restoration", Value: "{{ unban_at }}", OptionalValue: "{{ unban_at }}"},
				)+"\n"+
					emailCalloutPanel("Next steps", "{{ appeal_hint }}", "#eaecf0", "#98a2b3", "#f8fafc", "#475467", "#344054", "{{ appeal_hint }}"),
			),
		},
		i18n.LangZhCN: {
			Subject: "[{{ site_name }}] 账号访问受限通知",
			HTML: emailHTMLLayoutWithBadge(
				emailStatusBadge("{{ ban_type }}", "#fef2f2", "#fecaca", "#b91c1c", "{{ ban_type }}"),
				"账号访问已受限",
				"您的账号当前暂时无法访问 {{ site_name }}，限制详情如下。",
				emailDetailTableRows(
					emailDetailRow{Label: "限制时长", Value: "{{ ban_duration }}"},
					emailDetailRow{Label: "预计恢复时间", Value: "{{ unban_at }}", OptionalValue: "{{ unban_at }}"},
				)+"\n"+
					emailCalloutPanel("处理说明", "{{ appeal_hint }}", "#eaecf0", "#98a2b3", "#f8fafc", "#475467", "#344054", "{{ appeal_hint }}"),
			),
		},
		i18n.LangZhTW: {
			Subject: "[{{ site_name }}] 帳號存取受限通知",
			HTML: emailHTMLLayoutWithBadge(
				emailStatusBadge("{{ ban_type }}", "#fef2f2", "#fecaca", "#b91c1c", "{{ ban_type }}"),
				"帳號存取已受限",
				"您的帳號目前暫時無法存取 {{ site_name }}，限制詳情如下。",
				emailDetailTableRows(
					emailDetailRow{Label: "限制時長", Value: "{{ ban_duration }}"},
					emailDetailRow{Label: "預計恢復時間", Value: "{{ unban_at }}", OptionalValue: "{{ unban_at }}"},
				)+"\n"+
					emailCalloutPanel("處理說明", "{{ appeal_hint }}", "#eaecf0", "#98a2b3", "#f8fafc", "#475467", "#344054", "{{ appeal_hint }}"),
			),
		},
	}
}

func emailHTMLLayout(title, intro, content string) string {
	return emailHTMLLayoutWithBadge("", title, intro, content)
}

func emailHTMLLayoutWithBadge(badge, title, intro, content string) string {
	badgeBlock := ""
	if strings.TrimSpace(badge) != "" {
		badgeBlock = indentEmailHTML(badge, "                ") + "\n"
	}
	return `<!doctype html>
<html>
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width,initial-scale=1">
    <meta name="color-scheme" content="light">
  </head>
  <body style="margin:0;padding:0;background:#f4f6f8;color:#101828;font-family:Arial,'Helvetica Neue',sans-serif;">
    <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="background:#f4f6f8;">
      <tr>
        <td align="center" style="padding:32px 16px;">
          <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="max-width:600px;background:#ffffff;border:1px solid #e4e7ec;border-radius:8px;overflow:hidden;">
            <tr>
              <td style="padding:20px 32px;border-bottom:1px solid #eaecf0;">
                <table role="presentation" cellspacing="0" cellpadding="0">
                  <tr>
                    <td data-email-optional-url="{{ logo_url }}" style="padding-right:12px;vertical-align:middle;">
                      <img src="{{ logo_url }}" alt="{{ site_name }}" style="display:block;max-width:160px;max-height:36px;border:0;">
                    </td>
                    <td style="vertical-align:middle;font-size:16px;font-weight:700;color:#101828;">{{ site_name }}</td>
                  </tr>
                </table>
              </td>
            </tr>
            <tr>
              <td style="padding:36px 32px;">
` + badgeBlock + `                <h1 style="margin:0 0 14px;font-size:24px;line-height:32px;font-weight:700;color:#101828;">` + title + `</h1>
                <p style="margin:0;color:#475467;font-size:16px;line-height:26px;">` + intro + `</p>
` + indentEmailHTML(content, "                ") + `
              </td>
            </tr>
            <tr>
              <td style="padding:20px 32px;border-top:1px solid #eaecf0;color:#98a2b3;font-size:12px;line-height:18px;">&copy; {{ current_year }} {{ site_name }}</td>
            </tr>
          </table>
        </td>
      </tr>
    </table>
  </body>
</html>`
}

// emailOptOutFooterAnchor 是 emailHTMLLayout 页脚版权行的注入锚点（布局中唯一）。
const emailOptOutFooterAnchor = `">&copy; {{ current_year }} {{ site_name }}</td>`

// withOptOutHint 给通知类事件的默认模板页脚追加“关闭通知”提示；事务性邮件（验证码/重置密码/测试邮件）不加。
func withOptOutHint(templates map[string]defaultEmailTemplate) map[string]defaultEmailTemplate {
	for locale, template := range templates {
		template.HTML = strings.Replace(template.HTML, emailOptOutFooterAnchor, "\">"+emailOptOutHint(locale)+"&copy; {{ current_year }} {{ site_name }}</td>", 1)
		templates[locale] = template
	}
	return templates
}

// emailOptOutHint 返回按语言区分的提示段落；链接走 {{ notification_settings_url }}，未配置站点地址时整段被渲染管线移除。

// emailEnumValueTranslations 把模板中枚举型变量的原始值按邮件语言本地化：
// 键为变量名，内层为 原始值 → 展示文本。未收录的值原样保留。
var emailEnumValueTranslations = map[string]map[string]map[string]string{
	"reset_period": {
		i18n.LangEn:   {"never": "Never", "daily": "Daily", "weekly": "Weekly", "monthly": "Monthly", "custom": "Custom"},
		i18n.LangZhTW: {"never": "不重置", "daily": "每日重置", "weekly": "每週重置", "monthly": "每月重置", "custom": "自訂週期"},
		i18n.LangZhCN: {"never": "不重置", "daily": "每日重置", "weekly": "每週重置", "monthly": "每月重置", "custom": "自訂週期"},
	},
	"subscription_source": {
		i18n.LangEn:   {"wallet": "Wallet purchase", "order": "Online payment", "redemption": "Redemption code", "admin": "Admin assigned", "auto": "System grant"},
		i18n.LangZhTW: {"wallet": "錢包餘額購買", "order": "線上支付購買", "redemption": "兌換碼兌換", "admin": "管理員分配", "auto": "系統贈送"},
		i18n.LangZhCN: {"wallet": "钱包余额购买", "order": "在线支付购买", "redemption": "兑换码兑换", "admin": "管理员分配", "auto": "系统赠送"},
	},
	"payment_method": {
		i18n.LangEn:   {"wallet": "Wallet balance", "balance": "Balance", "stripe": "Stripe", "epay": "Epay", "creem": "Creem", "waffo_pancake": "Waffo Pancake", "waffo": "Waffo", "alipay": "Alipay", "wxpay": "WeChat Pay", "qqpay": "QQ Wallet", "admin": "Admin", "redemption": "Redemption code"},
		i18n.LangZhTW: {"wallet": "錢包餘額", "balance": "餘額支付", "stripe": "Stripe", "epay": "易支付", "creem": "Creem", "waffo_pancake": "Waffo Pancake", "waffo": "Waffo", "alipay": "支付寶", "wxpay": "微信支付", "qqpay": "QQ 錢包", "admin": "管理員", "redemption": "兌換碼"},
		i18n.LangZhCN: {"wallet": "钱包余额", "balance": "余额支付", "stripe": "Stripe", "epay": "易支付", "creem": "Creem", "waffo_pancake": "Waffo Pancake", "waffo": "Waffo", "alipay": "支付宝", "wxpay": "微信支付", "qqpay": "QQ 钱包", "admin": "管理员", "redemption": "兑换码"},
	},
	"payment_provider": {
		i18n.LangEn:   {"wallet": "Wallet balance", "balance": "Balance", "stripe": "Stripe", "epay": "Epay", "creem": "Creem", "waffo_pancake": "Waffo Pancake", "waffo": "Waffo", "admin": "Admin"},
		i18n.LangZhTW: {"wallet": "錢包餘額", "balance": "餘額支付", "stripe": "Stripe", "epay": "易支付", "creem": "Creem", "waffo_pancake": "Waffo Pancake", "waffo": "Waffo", "admin": "管理員"},
		i18n.LangZhCN: {"wallet": "钱包余额", "balance": "余额支付", "stripe": "Stripe", "epay": "易支付", "creem": "Creem", "waffo_pancake": "Waffo Pancake", "waffo": "Waffo", "admin": "管理员"},
	},
	"test_mode": {
		i18n.LangEn:   {"scheduled_all": "Scheduled full test", "passive_recovery": "Passive recovery"},
		i18n.LangZhTW: {"scheduled_all": "計畫全量測試", "passive_recovery": "被動恢復"},
		i18n.LangZhCN: {"scheduled_all": "计划全量测试", "passive_recovery": "被动恢复"},
	},
	"allow_wallet_overflow": {
		i18n.LangEn:   {"true": "Allowed", "false": "Not allowed"},
		i18n.LangZhTW: {"true": "允許", "false": "不允許"},
		i18n.LangZhCN: {"true": "允许", "false": "不允许"},
	},
	"unban_source": {
		i18n.LangEn:   {"admin": "Restored by administrator", "risk": "Restriction lifted by risk review", "expired": "Temporary restriction expired"},
		i18n.LangZhTW: {"admin": "管理員手動恢復", "risk": "風控解除停用", "expired": "暫時停用到期自動恢復"},
		i18n.LangZhCN: {"admin": "管理员手动解封", "risk": "风控解除封禁", "expired": "临时封禁到期自动恢复"},
	},
}

// localizeEmailVariableValues 按邮件语言就地翻译枚举型变量的值。
func localizeEmailVariableValues(values map[string]string, locale string) {
	for key, translations := range emailEnumValueTranslations {
		raw := strings.TrimSpace(values[key])
		if raw == "" {
			continue
		}
		byValue := translations[locale]
		if byValue == nil {
			continue
		}
		if localized, ok := byValue[raw]; ok {
			values[key] = localized
		}
	}
}
func emailOptOutHint(locale string) string {
	var prefix, label, suffix string
	switch locale {
	case i18n.LangZhTW:
		prefix, label, suffix = "不想接收此類郵件？可在 ", "通知設定", " 中調整通知偏好。"
	case i18n.LangEn:
		prefix, label, suffix = "Don't want these emails? Update your preferences in ", "notification settings", "."
	default:
		prefix, label, suffix = "不想接收此类邮件？可在 ", "通知设置", " 中调整通知偏好。"
	}
	return `<p data-email-optional-url="{{ notification_settings_url }}" style="margin:0 0 8px;color:#98a2b3;font-size:12px;line-height:18px;">` + prefix + `<a href="{{ notification_settings_url }}" target="_blank" style="color:#98a2b3;text-decoration:underline;">` + label + `</a>` + suffix + "</p>\n"
}

func emailActionButton(label, actionURL string) string {
	return `<table role="presentation" data-email-optional-url="` + actionURL + `" cellspacing="0" cellpadding="0" style="margin-top:26px;">
  <tr>
    <td style="border-radius:6px;background:#2563eb;">
      <a href="` + actionURL + `" target="_blank" style="display:inline-block;padding:12px 20px;color:#ffffff;text-decoration:none;font-size:15px;font-weight:700;line-height:20px;">` + label + `</a>
    </td>
  </tr>
</table>`
}

type emailDetailRow struct {
	Label         string
	Value         string
	OptionalValue string
}

func emailStatusBadge(label, bgColor, borderColor, textColor, optionalValue string) string {
	optAttr := ""
	if optionalValue != "" {
		optAttr = ` ` + emailOptionalValueAttribute + `="` + optionalValue + `"`
	}
	return `<div` + optAttr + ` style="margin:0 0 14px;">
  <span style="display:inline-block;padding:4px 10px;border:1px solid ` + borderColor + `;border-radius:999px;background:` + bgColor + `;color:` + textColor + `;font-size:12px;line-height:16px;font-weight:700;">` + label + `</span>
</div>`
}

func emailCalloutPanel(label, content, borderColor, accentColor, bgColor, labelColor, textColor, optionalValue string) string {
	optAttr := ""
	if optionalValue != "" {
		optAttr = ` ` + emailOptionalValueAttribute + `="` + optionalValue + `"`
	}
	return `<div` + optAttr + ` style="margin-top:24px;padding:16px 18px;border:1px solid ` + borderColor + `;border-left:3px solid ` + accentColor + `;border-radius:6px;background:` + bgColor + `;">
  <div style="margin:0 0 6px;font-size:12px;line-height:18px;font-weight:700;color:` + labelColor + `;">` + label + `</div>
  <div style="margin:0;color:` + textColor + `;font-size:14px;line-height:22px;white-space:pre-wrap;word-break:break-word;">` + content + `</div>
</div>`
}

func emailDetailTable(items ...string) string {
	rows := make([]emailDetailRow, 0, len(items)/2)
	for index := 0; index+1 < len(items); index += 2 {
		rows = append(rows, emailDetailRow{Label: items[index], Value: items[index+1]})
	}
	return emailDetailTableRows(rows...)
}

func emailDetailTableRows(items ...emailDetailRow) string {
	var rows strings.Builder
	for index, item := range items {
		optAttr := ""
		if item.OptionalValue != "" {
			optAttr = ` ` + emailOptionalValueAttribute + `="` + item.OptionalValue + `"`
		}
		borderStyle := ""
		if index > 0 {
			borderStyle = "border-top:1px solid #eaecf0;"
		}
		rows.WriteString(`<tr` + optAttr + `>
    <td style="width:36%;padding:11px 14px;` + borderStyle + `color:#667085;font-size:13px;line-height:20px;vertical-align:top;">` + item.Label + `</td>
    <td style="padding:11px 14px;` + borderStyle + `color:#101828;font-size:14px;line-height:20px;font-weight:600;vertical-align:top;white-space:pre-wrap;word-break:break-word;">` + item.Value + `</td>
  </tr>`)
	}
	return `<table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="margin-top:24px;border:1px solid #eaecf0;border-radius:6px;border-collapse:separate;overflow:hidden;">
` + rows.String() + `
</table>`
}

func emailTextPanel(content string) string {
	return `<div style="margin-top:24px;padding:16px;border:1px solid #eaecf0;border-radius:6px;background:#f8fafc;color:#344054;font-size:14px;line-height:22px;white-space:pre-wrap;word-break:break-word;">` + content + `</div>`
}

func indentEmailHTML(source, indent string) string {
	lines := strings.Split(strings.TrimSpace(source), "\n")
	for index := range lines {
		lines[index] = indent + lines[index]
	}
	return strings.Join(lines, "\n")
}
