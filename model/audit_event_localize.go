package model

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// auditReasonText 把审计 details 里的原因代码翻译为可读文本，未收录的代码原样保留。
var auditReasonText = map[string]localizedLogText{
	"invalid_signature":             {ZH: "签名无效", EN: "invalid signature"},
	"invalid_token":                 {ZH: "重置令牌无效或已过期", EN: "invalid or expired reset token"},
	"invalid_code":                  {ZH: "验证码无效", EN: "invalid verification code"},
	"oauth_state_invalid":           {ZH: "state 参数无效", EN: "invalid state parameter"},
	LoginAuditReasonUserNotFound:    {ZH: "账号不存在", EN: "account not found"},
	LoginAuditReasonAccountDisabled: {ZH: "账号已被禁用", EN: "account disabled"},
}

var auditAuthMethodLabels = map[string]localizedLogText{
	"password":     {ZH: "密码", EN: "Password"},
	"session":      {ZH: "会话", EN: "Session"},
	"access_token": {ZH: "访问令牌", EN: "Access token"},
	"passkey":      {ZH: "通行密钥", EN: "Passkey"},
	"telegram":     {ZH: "Telegram", EN: "Telegram"},
	"email_reset":  {ZH: "邮箱重置", EN: "Email reset"},
	"public":       {ZH: "匿名", EN: "Public"},
	"system":       {ZH: "系统", EN: "System"},
}

var auditResourceTypeLabels = map[string]localizedLogText{
	"user":                     {ZH: "用户", EN: "User"},
	"channel":                  {ZH: "渠道", EN: "Channel"},
	"token":                    {ZH: "令牌", EN: "Token"},
	"session":                  {ZH: "会话", EN: "Session"},
	"redemption":               {ZH: "兑换码", EN: "Redemption code"},
	"subscription":             {ZH: "订阅", EN: "Subscription"},
	"subscription_plan":        {ZH: "订阅套餐", EN: "Subscription plan"},
	"option":                   {ZH: "系统设置", EN: "System setting"},
	"topup":                    {ZH: "充值订单", EN: "Top-up order"},
	"risk_rule":                {ZH: "风控规则", EN: "Risk rule"},
	"email_log":                {ZH: "邮件日志", EN: "Email log"},
	"checkin":                  {ZH: "签到", EN: "Check-in"},
	"passkey":                  {ZH: "通行密钥", EN: "Passkey"},
	"custom_oauth":             {ZH: "自定义 OAuth", EN: "Custom OAuth"},
	"oauth_ownership_transfer": {ZH: "OAuth 归属转移", EN: "OAuth ownership transfer"},
	"log":                      {ZH: "日志", EN: "Log"},
	"model":                    {ZH: "模型", EN: "Model"},
	"vendor":                   {ZH: "供应商", EN: "Vendor"},
	"prefill_group":            {ZH: "预填组", EN: "Prefill group"},
	"deployment":               {ZH: "部署", EN: "Deployment"},
	"loan":                     {ZH: "词元贷", EN: "Token loan"},
	"resource":                 {ZH: "资源", EN: "Resource"},
	"generic":                  {ZH: "资源", EN: "Resource"},
}

// auditActionLabels 为每个审计动作提供中英文短标签，供前端动作列显示。
var auditActionLabels = map[string]localizedLogText{
	"login":                          {ZH: "登录", EN: "Login"},
	"auth.login_success":             {ZH: "登录成功", EN: "Login"},
	"auth.access_token_invalid":      {ZH: "访问令牌无效", EN: "Invalid access token"},
	"auth.user_id_mismatch":          {ZH: "用户请求头不匹配", EN: "User header mismatch"},
	"auth.insufficient_privilege":    {ZH: "权限不足", EN: "Insufficient privilege"},
	"auth.oauth_blocked":             {ZH: "OAuth 登录被拦截", EN: "OAuth login blocked"},
	"auth.passkey_blocked":           {ZH: "通行密钥登录被拦截", EN: "Passkey login blocked"},
	"auth.passkey_failure":           {ZH: "通行密钥登录失败", EN: "Passkey login failure"},
	"auth.telegram_blocked":          {ZH: "Telegram 登录被拦截", EN: "Telegram login blocked"},
	"auth.telegram_failure":          {ZH: "Telegram 登录失败", EN: "Telegram login failure"},
	"access_token.generate":          {ZH: "生成访问令牌", EN: "Generate access token"},
	"access_token.revoke":            {ZH: "撤销访问令牌", EN: "Revoke access token"},
	"channel.create":                 {ZH: "创建渠道", EN: "Create channel"},
	"channel.update":                 {ZH: "更新渠道", EN: "Update channel"},
	"channel.delete":                 {ZH: "删除渠道", EN: "Delete channel"},
	"channel.delete_batch":           {ZH: "批量删除渠道", EN: "Batch delete channels"},
	"channel.delete_disabled":        {ZH: "删除禁用渠道", EN: "Delete disabled channels"},
	"channel.key_view":               {ZH: "查看渠道密钥", EN: "View channel key"},
	"channel.key_update":             {ZH: "更新渠道密钥", EN: "Update channel key"},
	"channel.tag_disable":            {ZH: "按标签禁用渠道", EN: "Disable channels by tag"},
	"channel.tag_enable":             {ZH: "按标签启用渠道", EN: "Enable channels by tag"},
	"channel.tag_edit":               {ZH: "编辑渠道标签", EN: "Edit channel tag"},
	"channel.tag_batch_set":          {ZH: "批量设置渠道标签", EN: "Batch set channel tags"},
	"channel.copy":                   {ZH: "复制渠道", EN: "Copy channel"},
	"channel.multi_key_manage":       {ZH: "渠道多密钥操作", EN: "Channel multi-key operation"},
	"channel.status_update":          {ZH: "更新渠道状态", EN: "Update channel status"},
	"channel.status_update_batch":    {ZH: "批量更新渠道状态", EN: "Batch update channel status"},
	"channel.upstream_apply":         {ZH: "应用上游模型变更", EN: "Apply upstream model changes"},
	"channel.upstream_apply_all":     {ZH: "批量应用上游模型变更", EN: "Apply upstream changes to all channels"},
	"channel.upstream_detect_all":    {ZH: "检测上游模型", EN: "Detect upstream models"},
	"custom_oauth.create":            {ZH: "创建自定义 OAuth", EN: "Create custom OAuth"},
	"custom_oauth.update":            {ZH: "更新自定义 OAuth", EN: "Update custom OAuth"},
	"custom_oauth.delete":            {ZH: "删除自定义 OAuth", EN: "Delete custom OAuth"},
	"data_access.email_log_view":     {ZH: "查看邮件日志", EN: "View email log"},
	"data_access.email_logs_view":    {ZH: "查看邮件日志列表", EN: "View email log list"},
	"data_access.redemption_view":    {ZH: "查看兑换码", EN: "View redemption code"},
	"data_access.redemptions_view":   {ZH: "查看兑换码列表", EN: "View redemption code list"},
	"data_access.user_sessions_view": {ZH: "查看用户会话", EN: "View user sessions"},
	"data_access.user_token_view":    {ZH: "查看用户令牌", EN: "View user token"},
	"data_access.user_tokens_view":   {ZH: "查看用户令牌列表", EN: "View user token list"},
	"deployment.create":              {ZH: "创建部署", EN: "Create deployment"},
	"deployment.update":              {ZH: "更新部署", EN: "Update deployment"},
	"deployment.delete":              {ZH: "删除部署", EN: "Delete deployment"},
	"email.test":                     {ZH: "发送测试邮件", EN: "Send test email"},
	"email.template_update":          {ZH: "更新邮件模板", EN: "Update email template"},
	"email.template_restore":         {ZH: "恢复邮件模板", EN: "Restore email template"},
	"generic":                        {ZH: "通用请求", EN: "Generic request"},
	"log.clear":                      {ZH: "清除历史日志", EN: "Clear logs"},
	"log.cleanup_task":               {ZH: "日志清理任务", EN: "Log cleanup task"},
	"loan.ai_close":                  {ZH: "AI 自动结案", EN: "AI auto-close"},
	"loan.ai_decision":               {ZH: "AI 结案", EN: "AI decision"},
	"loan.borrow":                    {ZH: "词元贷借入", EN: "Borrow"},
	"loan.checkin_repay":             {ZH: "签到自动还款", EN: "Check-in auto repayment"},
	"loan.default_decision":          {ZH: "逾期债权处置", EN: "Overdue resolution"},
	"loan.disclaimer_agreed":         {ZH: "同意放贷免责声明", EN: "Agree to lending disclaimer"},
	"loan.funding_matched":           {ZH: "借款撮合匹配", EN: "Funding matched"},
	"loan.offer_close":               {ZH: "关闭放贷挂单", EN: "Close lending offer"},
	"loan.offer_create":              {ZH: "创建放贷挂单", EN: "Create lending offer"},
	"loan.offer_withdraw":            {ZH: "撤回放贷挂单", EN: "Withdraw lending offer"},
	"loan.repay":                     {ZH: "提前还款", EN: "Early repayment"},
	"loan.repay_plan_change":         {ZH: "调整还款计划", EN: "Change repayment plan"},
	"model.create":                   {ZH: "创建模型", EN: "Create model"},
	"model.delete":                   {ZH: "删除模型", EN: "Delete model"},
	"model.sync_upstream":            {ZH: "同步上游模型", EN: "Sync upstream models"},
	"model.update":                   {ZH: "更新模型", EN: "Update model"},
	"option.clear_affinity_cache":    {ZH: "清除渠道亲和缓存", EN: "Clear channel affinity cache"},
	"option.passkey_domains_update":  {ZH: "更新通行密钥域名", EN: "Update passkey domains"},
	"option.payment_compliance":      {ZH: "确认支付合规", EN: "Confirm payment compliance"},
	"option.reset_ratio":             {ZH: "重置模型倍率", EN: "Reset model ratios"},
	"option.update":                  {ZH: "更新系统设置", EN: "Update system setting"},
	"performance.clear_disk_cache":   {ZH: "清除磁盘缓存", EN: "Clear disk cache"},
	"performance.clear_logs":         {ZH: "清除运行日志", EN: "Clear log files"},
	"performance.gc":                 {ZH: "触发垃圾回收", EN: "Trigger garbage collection"},
	"prefill_group.create":           {ZH: "创建预填组", EN: "Create prefill group"},
	"prefill_group.delete":           {ZH: "删除预填组", EN: "Delete prefill group"},
	"prefill_group.update":           {ZH: "更新预填组", EN: "Update prefill group"},
	"redemption.create":              {ZH: "创建兑换码", EN: "Create redemption code"},
	"redemption.delete":              {ZH: "删除兑换码", EN: "Delete redemption code"},
	"redemption.delete_invalid":      {ZH: "删除无效兑换码", EN: "Delete invalid codes"},
	"redemption.update":              {ZH: "更新兑换码", EN: "Update redemption code"},
	"redemption.use":                 {ZH: "使用兑换码", EN: "Redeem code"},
	"session.admin_revoke":           {ZH: "管理员撤销会话", EN: "Admin revoke session"},
	"session.admin_revoke_all":       {ZH: "管理员撤销全部会话", EN: "Admin revoke all sessions"},
	"session.context_changed":        {ZH: "会话上下文变化", EN: "Session context changed"},
	"session.logout":                 {ZH: "退出登录", EN: "Logout"},
	"session.revoke":                 {ZH: "撤销会话", EN: "Revoke session"},
	"session.revoke_others":          {ZH: "撤销其他会话", EN: "Revoke other sessions"},
	"subscription.bind":              {ZH: "绑定订阅", EN: "Bind subscription"},
	"subscription.plan_create":       {ZH: "创建订阅套餐", EN: "Create subscription plan"},
	"subscription.plan_reset":        {ZH: "重置套餐订阅", EN: "Reset plan subscriptions"},
	"subscription.plan_update":       {ZH: "更新订阅套餐", EN: "Update subscription plan"},
	"subscription.user_create":       {ZH: "创建用户订阅", EN: "Create user subscription"},
	"subscription.user_delete":       {ZH: "删除用户订阅", EN: "Delete user subscription"},
	"subscription.user_invalidate":   {ZH: "作废用户订阅", EN: "Invalidate user subscription"},
	"subscription.user_plan_reset":   {ZH: "重置用户订阅", EN: "Reset user subscription"},
	"token.batch_delete":             {ZH: "批量删除令牌", EN: "Batch delete tokens"},
	"token.batch_key_view":           {ZH: "批量查看令牌密钥", EN: "Batch view token keys"},
	"token.create":                   {ZH: "创建令牌", EN: "Create token"},
	"token.delete":                   {ZH: "删除令牌", EN: "Delete token"},
	"token.key_view":                 {ZH: "查看令牌密钥", EN: "View token key"},
	"token.update":                   {ZH: "更新令牌", EN: "Update token"},
	"user.2fa_backup_codes":          {ZH: "生成两步验证备用码", EN: "Generate backup codes"},
	"user.2fa_disable":               {ZH: "强制禁用两步验证", EN: "Force disable two-factor"},
	"user.2fa_enable":                {ZH: "开启两步验证", EN: "Enable two-factor"},
	"user.2fa_setup":                 {ZH: "初始化两步验证", EN: "Set up two-factor"},
	"user.aff_transfer":              {ZH: "邀请额度转入余额", EN: "Transfer invite reward"},
	"user.binding_clear":             {ZH: "清除用户绑定", EN: "Clear user binding"},
	"user.checkin":                   {ZH: "签到", EN: "Check-in"},
	"user.create":                    {ZH: "创建用户", EN: "Create user"},
	"user.delete":                    {ZH: "删除用户", EN: "Delete user"},
	"user.email_bind":                {ZH: "绑定邮箱", EN: "Bind email"},
	"user.manage":                    {ZH: "管理用户", EN: "Manage user"},
	"user.oauth_bind":                {ZH: "绑定 OAuth", EN: "Bind OAuth"},
	"user.oauth_unbind":              {ZH: "解绑 OAuth", EN: "Unbind OAuth"},
	"user.oauth_ownership_confirm":   {ZH: "确认 OAuth 归属转移", EN: "Confirm OAuth ownership transfer"},
	"user.passkey_delete":            {ZH: "删除通行密钥", EN: "Delete passkey"},
	"user.passkey_register":          {ZH: "注册通行密钥", EN: "Register passkey"},
	"user.password_change":           {ZH: "修改密码", EN: "Change password"},
	"user.password_reset":            {ZH: "邮箱重置密码", EN: "Reset password by email"},
	"user.password_set":              {ZH: "设置密码", EN: "Set password"},
	"user.quota_add":                 {ZH: "增加用户额度", EN: "Add user quota"},
	"user.quota_override":            {ZH: "覆盖用户额度", EN: "Override user quota"},
	"user.quota_subtract":            {ZH: "扣减用户额度", EN: "Subtract user quota"},
	"user.register":                  {ZH: "注册", EN: "Register"},
	"user.reset_passkey":             {ZH: "重置通行密钥", EN: "Reset passkey"},
	"user.secure_verify":             {ZH: "安全验证", EN: "Secure verification"},
	"user.self_delete":               {ZH: "注销账号", EN: "Delete own account"},
	"user.setting_update":            {ZH: "更新个人设置", EN: "Update personal settings"},
	"user.token_create":              {ZH: "为用户创建令牌", EN: "Create token for user"},
	"user.token_delete":              {ZH: "删除用户令牌", EN: "Delete user token"},
	"user.token_update":              {ZH: "更新用户令牌", EN: "Update user token"},
	"user.topup_complete":            {ZH: "补单充值订单", EN: "Complete top-up order"},
	"user.update":                    {ZH: "更新用户", EN: "Update user"},
	"user.username_change":           {ZH: "修改用户名", EN: "Change username"},
	"vendor.create":                  {ZH: "创建供应商", EN: "Create vendor"},
	"vendor.delete":                  {ZH: "删除供应商", EN: "Delete vendor"},
	"vendor.update":                  {ZH: "更新供应商", EN: "Update vendor"},
}

// RenderAuditSummary 按动作模板生成审计摘要，details 中的原因代码先翻译为可读文本。
func RenderAuditSummary(action string, params map[string]interface{}, language string) string {
	return RenderOperationLogContent(action, localizeAuditReason(params, language), language)
}

// LocalizeAuditEvents 按查看者语言重新渲染摘要并填充各标签字段。
// 摘要优先用 details.op 中的动作与参数渲染，没有 op 时回退为事件动作加 details 顶层字段；
// 没有对应模板的动作保留写入时的摘要。
func LocalizeAuditEvents(items []*AuditEvent, language string) {
	for _, item := range items {
		if item == nil {
			continue
		}
		action, params := auditEventTemplateParams(item)
		if summary, ok := renderOperationLogContent(action, localizeAuditReason(params, language), language); ok {
			item.Summary = summary
		}
		item.ActionLabel = auditLabelText(auditActionLabels, action, language)
		item.AuthMethodLabel = auditAuthMethodLabel(item.AuthMethod, language)
		item.ResourceTypeLabel = auditLabelText(auditResourceTypeLabels, item.ResourceType, language)
	}
}

// auditEventTemplateParams 返回用于渲染摘要的动作与参数。
func auditEventTemplateParams(item *AuditEvent) (string, map[string]interface{}) {
	var details map[string]interface{}
	if item.Details != "" {
		_ = common.UnmarshalJsonStr(item.Details, &details)
	}
	return auditDetailsTemplateParams(item.Action, details)
}

// auditDetailsTemplateParams 优先取 details.op 中的动作与参数，否则用事件动作加 details 顶层字段。
func auditDetailsTemplateParams(action string, details map[string]interface{}) (string, map[string]interface{}) {
	if len(details) == 0 {
		return action, nil
	}
	if op, ok := details["op"].(map[string]interface{}); ok {
		if opAction, _ := op["action"].(string); opAction != "" {
			params, _ := op["params"].(map[string]interface{})
			return opAction, params
		}
	}
	params := make(map[string]interface{}, len(details))
	for key, value := range details {
		switch key {
		case "op", "admin_info", "audit_info":
			continue
		}
		params[key] = value
	}
	return action, params
}

// RenderAuditSummaryFromDetails 按已编码的 details 生成摘要，供写入审计事件时统一渲染；没有模板时返回动作键。
func RenderAuditSummaryFromDetails(action, details, language string) string {
	var decoded map[string]interface{}
	if details != "" {
		_ = common.UnmarshalJsonStr(details, &decoded)
	}
	templateAction, params := auditDetailsTemplateParams(action, decoded)
	if summary, ok := renderOperationLogContent(templateAction, localizeAuditReason(params, language), language); ok {
		return summary
	}
	return action
}

func localizeAuditReason(params map[string]interface{}, language string) map[string]interface{} {
	reason, ok := params["reason"].(string)
	if !ok {
		return params
	}
	text, known := auditReasonText[reason]
	if !known {
		return params
	}
	copied := make(map[string]interface{}, len(params))
	for key, value := range params {
		copied[key] = value
	}
	copied["reason"] = localizedText(text, language)
	return copied
}

func auditAuthMethodLabel(method, language string) string {
	if provider, ok := strings.CutPrefix(method, "oauth:"); ok && provider != "" {
		if NormalizeLogLanguage(language) == LogLanguageEN {
			return "OAuth (" + provider + ")"
		}
		return "OAuth（" + provider + "）"
	}
	return auditLabelText(auditAuthMethodLabels, method, language)
}

// auditLabelText 返回指定语言的标签，未收录的值原样返回。
func auditLabelText(labels map[string]localizedLogText, value, language string) string {
	if value == "" {
		return ""
	}
	text, ok := labels[value]
	if !ok {
		return value
	}
	return localizedText(text, language)
}
