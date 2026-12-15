package model

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/types"
)

type localizedLogText struct {
	ZH string
	EN string
}

var operationLogTemplates = map[string]localizedLogText{
	"login": {ZH: "通过 ${method} 登录成功", EN: "Logged in successfully via ${method}"},

	"user.create":           {ZH: "创建了用户 ${username}（角色 ${role}）", EN: "Created user ${username} (role ${role})"},
	"user.update":           {ZH: "更新了用户 ${username}（ID：${id}）", EN: "Updated user ${username} (ID: ${id})"},
	"user.delete":           {ZH: "删除了用户 ${username}（ID：${id}）", EN: "Deleted user ${username} (ID: ${id})"},
	"user.manage":           {ZH: "对用户 ${username}（ID：${id}）执行了 ${action} 操作", EN: "Performed ${action} on user ${username} (ID: ${id})"},
	"user.quota_add":        {ZH: "增加了用户额度 ${quota}", EN: "Increased user quota by ${quota}"},
	"user.quota_subtract":   {ZH: "减少了用户额度 ${quota}", EN: "Decreased user quota by ${quota}"},
	"user.quota_override":   {ZH: "将用户额度从 ${from} 覆盖为 ${to}", EN: "Overrode user quota from ${from} to ${to}"},
	"user.binding_clear":    {ZH: "清除了用户 ${username} 的 ${bindingType} 绑定", EN: "Cleared ${bindingType} binding for user ${username}"},
	"user.2fa_disable":      {ZH: "强制禁用了用户的两步验证", EN: "Force-disabled two-factor authentication for the user"},
	"user.passkey_register": {ZH: "注册了通行密钥", EN: "Registered a passkey"},
	"user.passkey_delete":   {ZH: "删除了通行密钥", EN: "Deleted a passkey"},
	"user.topup_complete":   {ZH: "完成了用户充值订单补单", EN: "Completed top-up order for the user"},
	"user.reset_passkey":    {ZH: "重置了用户通行密钥", EN: "Reset the user passkey"},
	"user.oauth_unbind":     {ZH: "移除了用户的 OAuth 绑定", EN: "Removed an OAuth binding for the user"},

	"option.update":                {ZH: "更新了系统设置 ${key}", EN: "Updated system setting ${key}"},
	"option.payment_compliance":    {ZH: "确认了支付合规设置", EN: "Confirmed payment compliance"},
	"option.reset_ratio":           {ZH: "重置了模型倍率", EN: "Reset model ratios"},
	"option.clear_affinity_cache":  {ZH: "清除了渠道亲和缓存", EN: "Cleared channel affinity cache"},
	"email.test":                   {ZH: "使用 ${provider} 发送了测试邮件", EN: "Sent a test email using ${provider}"},
	"email.template_update":        {ZH: "更新了邮件模板 ${event}（${locale}）", EN: "Updated email template ${event} (${locale})"},
	"email.template_restore":       {ZH: "恢复了邮件模板 ${event}（${locale}）", EN: "Restored email template ${event} (${locale})"},
	"custom_oauth.create":          {ZH: "创建了自定义 OAuth 提供方", EN: "Created a custom OAuth provider"},
	"custom_oauth.update":          {ZH: "更新了自定义 OAuth 提供方", EN: "Updated a custom OAuth provider"},
	"custom_oauth.delete":          {ZH: "删除了自定义 OAuth 提供方", EN: "Deleted a custom OAuth provider"},
	"performance.clear_disk_cache": {ZH: "清除了磁盘缓存", EN: "Cleared disk cache"},
	"performance.gc":               {ZH: "触发了垃圾回收", EN: "Triggered garbage collection"},
	"performance.clear_logs":       {ZH: "清除了运行日志文件", EN: "Cleared log files"},

	"channel.create":              {ZH: "创建了渠道 ${name}（类型 ${type}，数量 ${count}）", EN: "Created channel ${name} (type ${type}, count ${count})"},
	"channel.update":              {ZH: "更新了渠道 ${name}（ID：${id}）", EN: "Updated channel ${name} (ID: ${id})"},
	"channel.delete":              {ZH: "删除了渠道 ${name}（ID：${id}）", EN: "Deleted channel ${name} (ID: ${id})"},
	"channel.delete_batch":        {ZH: "批量删除了 ${count} 个渠道", EN: "Batch deleted ${count} channels"},
	"channel.delete_disabled":     {ZH: "删除了全部已禁用渠道（${count} 个）", EN: "Deleted all disabled channels (${count})"},
	"channel.key_view":            {ZH: "查看了渠道密钥 ${name}（ID：${id}）", EN: "Viewed channel key ${name} (ID: ${id})"},
	"channel.tag_disable":         {ZH: "禁用了标签为 ${tag} 的渠道", EN: "Disabled channels with tag ${tag}"},
	"channel.tag_enable":          {ZH: "启用了标签为 ${tag} 的渠道", EN: "Enabled channels with tag ${tag}"},
	"channel.tag_edit":            {ZH: "编辑了标签为 ${tag} 的渠道", EN: "Edited channels with tag ${tag}"},
	"channel.tag_batch_set":       {ZH: "为 ${count} 个渠道批量设置了标签", EN: "Batch set tag for ${count} channels"},
	"channel.copy":                {ZH: "复制了渠道（源 ID：${sourceId}）到 ${name}（新 ID：${id}）", EN: "Copied channel (source ID: ${sourceId}) to ${name} (new ID: ${id})"},
	"channel.multi_key_manage":    {ZH: "对渠道（ID：${id}）执行了多密钥操作 ${action}", EN: "Multi-key management ${action} on channel (ID: ${id})"},
	"channel.status_update":       {ZH: "更新了渠道状态（ID：${id}，状态：${status}）", EN: "Updated channel status (ID: ${id}, status: ${status})"},
	"channel.status_update_batch": {ZH: "批量更新了渠道状态（成功 ${success_count}，失败 ${failed_count}，状态：${status}）", EN: "Batch updated channel status (succeeded: ${success_count}, failed: ${failed_count}, status: ${status})"},
	"channel.upstream_apply":      {ZH: "将上游模型变更应用到渠道（ID：${id}）", EN: "Applied upstream model changes to channel (ID: ${id})"},
	"channel.upstream_apply_all":  {ZH: "将上游模型变更应用到 ${count} 个渠道", EN: "Applied upstream model changes to ${count} channels"},
	"channel.upstream_detect_all": {ZH: "启动了上游模型检测任务 ${task_id}", EN: "Started upstream model detection task ${task_id}"},

	"redemption.create":         {ZH: "创建了 ${count} 个名为 ${name} 的兑换码（每个 ${quota}）", EN: "Created ${count} redemption codes named ${name} (${quota} each)"},
	"redemption.update":         {ZH: "更新了兑换码", EN: "Updated a redemption code"},
	"redemption.delete":         {ZH: "删除了兑换码", EN: "Deleted a redemption code"},
	"redemption.delete_invalid": {ZH: "删除了无效兑换码", EN: "Deleted invalid redemption codes"},
	"prefill_group.create":      {ZH: "创建了预填组", EN: "Created a prefill group"},
	"prefill_group.update":      {ZH: "更新了预填组", EN: "Updated a prefill group"},
	"prefill_group.delete":      {ZH: "删除了预填组", EN: "Deleted a prefill group"},
	"vendor.create":             {ZH: "创建了供应商", EN: "Created a vendor"},
	"vendor.update":             {ZH: "更新了供应商", EN: "Updated a vendor"},
	"vendor.delete":             {ZH: "删除了供应商", EN: "Deleted a vendor"},
	"model.create":              {ZH: "创建了模型", EN: "Created a model"},
	"model.update":              {ZH: "更新了模型", EN: "Updated a model"},
	"model.delete":              {ZH: "删除了模型", EN: "Deleted a model"},
	"model.sync_upstream":       {ZH: "同步了上游模型", EN: "Synced upstream models"},
	"deployment.create":         {ZH: "创建了部署", EN: "Created a deployment"},
	"deployment.update":         {ZH: "更新了部署", EN: "Updated a deployment"},
	"deployment.delete":         {ZH: "删除了部署", EN: "Deleted a deployment"},

	"subscription.plan_create":     {ZH: "创建了订阅套餐", EN: "Created a subscription plan"},
	"subscription.plan_update":     {ZH: "更新了订阅套餐", EN: "Updated a subscription plan"},
	"subscription.bind":            {ZH: "绑定了订阅", EN: "Bound a subscription"},
	"subscription.plan_reset":      {ZH: "重置了套餐 ${plan_id} 的有效订阅", EN: "Reset active subscriptions for plan ${plan_id}"},
	"subscription.user_plan_reset": {ZH: "重置了用户 ${target_user_id} 在套餐 ${plan_id} 下的有效订阅", EN: "Reset active plan ${plan_id} subscriptions for user ${target_user_id}"},
	"log.clear":                    {ZH: "清除了历史日志", EN: "Cleared historical logs"},

	"loan.borrow":            {ZH: "词元贷借入 ${amount_usd} USD（当前债务 ${debt_after}）", EN: "Borrowed ${amount_usd} USD via token loan (outstanding debt ${debt_after})"},
	"loan.repay":             {ZH: "词元贷提前还款 ${amount}（抵息 ${interest_part}，抵本 ${principal_part}，手续费 ${fee_part}，剩余债务 ${debt_after}）", EN: "Early loan repayment of ${amount} (interest ${interest_part}, principal ${principal_part}, fee ${fee_part}, remaining debt ${debt_after})"},
	"loan.checkin_repay":     {ZH: "签到奖励自动还款 ${amount}（抵息 ${interest_part}，抵本 ${principal_part}，剩余债务 ${debt_after}）", EN: "Check-in reward auto-repaid ${amount} (interest ${interest_part}, principal ${principal_part}, remaining debt ${debt_after})"},
	"loan.ai_decision":       {ZH: "AI 业务员结案（工单 ${application_id}，模型 ${model}）：额度上限 ${credit_limit} USD，日利率 ${daily_rate}，免息 ${interest_free_days} 天；结论：${reply}", EN: "AI loan officer closed application ${application_id} (model ${model}): credit limit ${credit_limit} USD, daily rate ${daily_rate}, interest-free ${interest_free_days} days; reply: ${reply}"},
	"loan.ai_close":          {ZH: "AI 业务员工单 ${application_id} 到期未达成调整，已自动结案（模型 ${model}）", EN: "AI loan officer application ${application_id} auto-closed without adjustments (model ${model})"},
	"loan.disclaimer_agreed": {ZH: "同意放贷免责声明", EN: "Agreed to the lender disclaimer"},
	"loan.offer_create":      {ZH: "创建了放贷挂单（模式 ${mode}，金额 ${amount_usd} USD，固定日利率 ${rate_fixed}）", EN: "Created a lending offer (mode ${mode}, amount ${amount_usd} USD, fixed daily rate ${rate_fixed})"},
	"loan.offer_close":       {ZH: "关闭了放贷挂单 ${offer_id}", EN: "Closed lending offer ${offer_id}"},
	"loan.offer_withdraw":    {ZH: "撤回了放贷挂单 ${offer_id} 的闲置额度 ${refunded}", EN: "Withdrew idle quota ${refunded} from lending offer ${offer_id}"},
	"loan.funding_matched":   {ZH: "借款撮合匹配了 ${count} 笔资金（共 ${amount_usd} USD）", EN: "Borrow matched ${count} funding(s), totaling ${amount_usd} USD"},
	"loan.default_decision":  {ZH: "处置了逾期债权 ${funding_id}（动作 ${action}${extend_days}）", EN: "Resolved overdue funding ${funding_id} (action ${action}${extend_days})"},
	"loan.repay_plan_change": {ZH: "调整了借款 ${funding_id} 的还款计划为 ${plan}", EN: "Changed repayment plan of funding ${funding_id} to ${plan}"},

	// 审计事件：独立 audit_events 表记录的登录、凭证、会话与数据访问动作
	"auth.login_success":             {ZH: "登录成功", EN: "Logged in successfully"},
	"auth.access_token_invalid":      {ZH: "访问令牌无效", EN: "Invalid access token"},
	"auth.user_id_mismatch":          {ZH: "New-Api-User 请求头与访问令牌不匹配（请求头 ${header_user_id}，令牌 ${auth_user_id}）", EN: "New-Api-User mismatch: header=${header_user_id}, auth=${auth_user_id}"},
	"auth.insufficient_privilege":    {ZH: "权限不足（当前角色 ${role}，需要角色 ${required_role}）", EN: "Insufficient privilege: role=${role}, required=${required_role}"},
	"auth.oauth_blocked":             {ZH: "OAuth 登录被拦截（${provider}）：${reason}", EN: "OAuth login blocked (${provider}): ${reason}"},
	"auth.passkey_blocked":           {ZH: "通行密钥登录被拦截：${reason}", EN: "Passkey login blocked: ${reason}"},
	"auth.passkey_failure":           {ZH: "通行密钥登录验证失败", EN: "Passkey login verification failed"},
	"auth.telegram_blocked":          {ZH: "Telegram 登录被拦截：${reason}", EN: "Telegram login blocked: ${reason}"},
	"auth.telegram_failure":          {ZH: "Telegram 登录失败：${reason}", EN: "Telegram login failed: ${reason}"},
	"access_token.generate":          {ZH: "生成了系统访问令牌", EN: "Generated a system access token"},
	"access_token.revoke":            {ZH: "撤销了系统访问令牌", EN: "Revoked the system access token"},
	"channel.key_update":             {ZH: "更新了渠道 ${channel_name}（ID：${channel_id}）的密钥（${provider}，来源 ${source}）", EN: "Updated the ${provider} key of channel ${channel_name} (ID: ${channel_id}, source ${source})"},
	"data_access.email_log_view":     {ZH: "查看了邮件日志详情（${subject}）", EN: "Viewed email log detail (${subject})"},
	"data_access.email_logs_view":    {ZH: "查看了邮件日志列表", EN: "Viewed email log list"},
	"data_access.redemption_view":    {ZH: "查看了兑换码 ${name}（ID：${redemption_id}）", EN: "Viewed redemption code ${name} (ID: ${redemption_id})"},
	"data_access.redemptions_view":   {ZH: "查看了兑换码列表", EN: "Viewed redemption code list"},
	"data_access.user_sessions_view": {ZH: "查看了用户 ${username}（ID：${user_id}）的会话列表", EN: "Viewed sessions of user ${username} (ID: ${user_id})"},
	"data_access.user_token_view":    {ZH: "查看了用户 ${username}（ID：${user_id}）的令牌 ${token_name}（ID：${token_id}）", EN: "Viewed token ${token_name} (ID: ${token_id}) of user ${username} (ID: ${user_id})"},
	"data_access.user_tokens_view":   {ZH: "查看了用户 ${username}（ID：${user_id}）的令牌列表", EN: "Viewed token list of user ${username} (ID: ${user_id})"},
	"log.cleanup_task":               {ZH: "执行了历史日志清理任务（截止时间戳 ${target_timestamp}，任务 ${task_id}）", EN: "Ran log cleanup task (target timestamp ${target_timestamp}, task ${task_id})"},
	"option.passkey_domains_update":  {ZH: "更新了通行密钥域名设置", EN: "Updated passkey domain settings"},
	"redemption.use":                 {ZH: "使用了兑换码（${purchase_mode}，获得额度 ${quota}）", EN: "Redeemed a code (${purchase_mode}, quota ${quota})"},
	"session.admin_revoke":           {ZH: "撤销了用户 ${target_username}（ID：${target_user_id}）的会话 ${session_id}", EN: "Revoked session ${session_id} of user ${target_username} (ID: ${target_user_id})"},
	"session.admin_revoke_all":       {ZH: "撤销了用户 ${target_username}（ID：${target_user_id}）的全部 ${revoked_count} 个会话", EN: "Revoked all ${revoked_count} sessions of user ${target_username} (ID: ${target_user_id})"},
	"session.context_changed":        {ZH: "活跃会话的 IP 或 UA 发生变化（IP 变化：${ip_changed}，UA 变化：${ua_changed}）", EN: "Active session context changed (ip_changed=${ip_changed}, ua_changed=${ua_changed})"},
	"session.logout":                 {ZH: "退出了登录", EN: "Logged out"},
	"session.revoke":                 {ZH: "撤销了会话 ${session_id}", EN: "Revoked session ${session_id}"},
	"session.revoke_others":          {ZH: "撤销了其他 ${revoked_count} 个活跃会话", EN: "Revoked ${revoked_count} other active session(s)"},
	"subscription.user_create":       {ZH: "为用户 ${target_user_id} 创建了订阅（套餐 ${plan_id}，${purchase_mode}）", EN: "Created a subscription for user ${target_user_id} (plan ${plan_id}, ${purchase_mode})"},
	"subscription.user_delete":       {ZH: "删除了用户 ${target_user_id} 的订阅 ${subscription_id}（套餐 ${plan_id}）", EN: "Deleted subscription ${subscription_id} of user ${target_user_id} (plan ${plan_id})"},
	"subscription.user_invalidate":   {ZH: "作废了用户 ${target_user_id} 的订阅 ${subscription_id}（套餐 ${plan_id}）", EN: "Invalidated subscription ${subscription_id} of user ${target_user_id} (plan ${plan_id})"},
	"token.batch_delete":             {ZH: "批量删除了 ${deleted_count} 个令牌", EN: "Batch deleted ${deleted_count} token(s)"},
	"token.batch_key_view":           {ZH: "批量查看了 ${returned_count} 个令牌的明文密钥", EN: "Batch viewed ${returned_count} plaintext API key(s)"},
	"token.create":                   {ZH: "创建了令牌 ${token_name}（ID：${token_id}，分组 ${group}）", EN: "Created token ${token_name} (ID: ${token_id}, group ${group})"},
	"token.delete":                   {ZH: "删除了令牌（ID：${token_id}）", EN: "Deleted token (ID: ${token_id})"},
	"token.key_view":                 {ZH: "查看了令牌 ${token_name}（ID：${token_id}）的明文密钥", EN: "Viewed the plaintext API key of token ${token_name} (ID: ${token_id})"},
	"token.update":                   {ZH: "更新了令牌 ${token_name}（ID：${token_id}）", EN: "Updated token ${token_name} (ID: ${token_id})"},
	"user.2fa_backup_codes":          {ZH: "重新生成了两步验证备用码", EN: "Regenerated two-factor backup codes"},
	"user.2fa_enable":                {ZH: "开启了两步验证", EN: "Enabled two-factor authentication"},
	"user.2fa_setup":                 {ZH: "初始化了两步验证", EN: "Initialized two-factor authentication"},
	"user.aff_transfer":              {ZH: "将 ${quota} 邀请奖励转入余额", EN: "Transferred ${quota} invite reward to balance"},
	"user.checkin":                   {ZH: "${action}，获得额度 ${quota_awarded}", EN: "${action}, quota awarded ${quota_awarded}"},
	"user.email_bind":                {ZH: "将邮箱从 ${old_email} 改为 ${new_email}", EN: "Changed email from ${old_email} to ${new_email}"},
	"user.oauth_bind":                {ZH: "绑定了 ${provider} 账号", EN: "Bound ${provider} account"},
	"user.oauth_ownership_confirm":   {ZH: "确认 OAuth 账号归属转移（${provider}）：用户 ${previous_user_id} → ${target_user_id}", EN: "Confirmed OAuth ownership transfer (${provider}): user ${previous_user_id} → ${target_user_id}"},
	"user.password_change":           {ZH: "修改了密码", EN: "Changed password"},
	"user.password_set":              {ZH: "设置了密码", EN: "Set password"},
	"user.password_reset":            {ZH: "通过邮箱重置密码", EN: "Reset password via email"},
	"user.register":                  {ZH: "注册了账号 ${username}", EN: "Registered account ${username}"},
	"user.secure_verify":             {ZH: "安全验证（${method}）", EN: "Secure verification (${method})"},
	"user.self_delete":               {ZH: "注销了账号 ${username}", EN: "Deleted own account ${username}"},
	"user.setting_update":            {ZH: "更新了个人设置", EN: "Updated personal settings"},
	"user.token_create":              {ZH: "为用户 ${username} 创建了令牌 ${token_name}（ID：${token_id}）", EN: "Created token ${token_name} (ID: ${token_id}) for user ${username}"},
	"user.token_delete":              {ZH: "删除了用户 ${username} 的令牌（ID：${token_id}）", EN: "Deleted token (ID: ${token_id}) of user ${username}"},
	"user.token_update":              {ZH: "更新了用户 ${username} 的令牌 ${token_name}（ID：${token_id}）", EN: "Updated token ${token_name} (ID: ${token_id}) of user ${username}"},
	"user.username_change":           {ZH: "用户名从 ${from} 改为 ${to}", EN: "Changed username from ${from} to ${to}"},
	"generic":                        {ZH: "${method} ${route}", EN: "${method} ${route}"},
}

var newAPIErrorSummaries = map[string]localizedLogText{
	string(types.ErrorCodeInvalidRequest):               {ZH: "请求无效", EN: "Invalid request"},
	string(types.ErrorCodeSensitiveWordsDetected):       {ZH: "检测到敏感词", EN: "Sensitive words detected"},
	string(types.ErrorCodeViolationFeeGrokCSAM):         {ZH: "检测到违规内容（CSAM）", EN: "Policy-violating content detected (CSAM)"},
	string(types.ErrorCodeViolationFeeGrokModeration):   {ZH: "检测到违规内容（内容审核）", EN: "Policy-violating content detected (moderation)"},
	string(types.ErrorCodeCountTokenFailed):             {ZH: "计算令牌数失败", EN: "Failed to count tokens"},
	string(types.ErrorCodeModelPriceError):              {ZH: "计算模型价格失败", EN: "Failed to calculate model price"},
	string(types.ErrorCodeInvalidApiType):               {ZH: "API 类型无效", EN: "Invalid API type"},
	string(types.ErrorCodeJsonMarshalFailed):            {ZH: "JSON 序列化失败", EN: "Failed to encode JSON"},
	string(types.ErrorCodeDoRequestFailed):              {ZH: "发送请求失败", EN: "Failed to send request"},
	string(types.ErrorCodeGetChannelFailed):             {ZH: "获取渠道失败", EN: "Failed to get channel"},
	string(types.ErrorCodeGenRelayInfoFailed):           {ZH: "生成中继信息失败", EN: "Failed to generate relay information"},
	string(types.ErrorCodeChannelNoAvailableKey):        {ZH: "渠道没有可用密钥", EN: "No channel key is available"},
	string(types.ErrorCodeChannelParamOverrideInvalid):  {ZH: "渠道参数覆盖配置无效", EN: "Invalid channel parameter override"},
	string(types.ErrorCodeChannelHeaderOverrideInvalid): {ZH: "渠道请求头覆盖配置无效", EN: "Invalid channel header override"},
	string(types.ErrorCodeChannelModelMappedError):      {ZH: "渠道模型映射失败", EN: "Channel model mapping failed"},
	string(types.ErrorCodeChannelAwsClientError):        {ZH: "创建渠道 AWS 客户端失败", EN: "Failed to create channel AWS client"},
	string(types.ErrorCodeChannelInvalidKey):            {ZH: "渠道密钥无效", EN: "Invalid channel key"},
	string(types.ErrorCodeChannelResponseTimeExceeded):  {ZH: "渠道响应时间超限", EN: "Channel response time exceeded"},
	string(types.ErrorCodeReadRequestBodyFailed):        {ZH: "读取请求正文失败", EN: "Failed to read request body"},
	string(types.ErrorCodeConvertRequestFailed):         {ZH: "转换请求失败", EN: "Failed to convert request"},
	string(types.ErrorCodeAccessDenied):                 {ZH: "访问被拒绝", EN: "Access denied"},
	string(types.ErrorCodeBadRequestBody):               {ZH: "请求正文无效", EN: "Invalid request body"},
	string(types.ErrorCodeReadResponseBodyFailed):       {ZH: "读取响应正文失败", EN: "Failed to read response body"},
	string(types.ErrorCodeBadResponseStatusCode):        {ZH: "响应状态码异常", EN: "Unexpected response status code"},
	string(types.ErrorCodeBadResponse):                  {ZH: "响应无效", EN: "Invalid response"},
	string(types.ErrorCodeBadResponseBody):              {ZH: "响应正文无效", EN: "Invalid response body"},
	string(types.ErrorCodeEmptyResponse):                {ZH: "响应为空", EN: "Empty response"},
	string(types.ErrorCodeAwsInvokeError):               {ZH: "调用 AWS 服务失败", EN: "Failed to invoke AWS service"},
	string(types.ErrorCodeModelNotFound):                {ZH: "未找到模型", EN: "Model not found"},
	string(types.ErrorCodePromptBlocked):                {ZH: "提示词被拦截", EN: "Prompt blocked"},
	string(types.ErrorCodeQueryDataError):               {ZH: "查询数据失败", EN: "Failed to query data"},
	string(types.ErrorCodeUpdateDataError):              {ZH: "更新数据失败", EN: "Failed to update data"},
	string(types.ErrorCodeInsufficientUserQuota):        {ZH: "用户额度不足", EN: "Insufficient user quota"},
	string(types.ErrorCodePreConsumeTokenQuotaFailed):   {ZH: "预扣费失败", EN: "Failed to pre-consume quota"},
}

var statusCodePrefixPattern = regexp.MustCompile(`^status_code=(\d+),?\s*`)
var statusCodeSuffixPattern = regexp.MustCompile(` \(status_code=(\d+)\)$`)

func localizedText(text localizedLogText, language string) string {
	if NormalizeLogLanguage(language) == LogLanguageEN {
		return text.EN
	}
	return text.ZH
}

func renderOperationLogContent(action string, params map[string]interface{}, language string) (string, bool) {
	template, ok := operationLogTemplates[action]
	if !ok {
		return "", false
	}
	rendered := os.Expand(localizedText(template, language), func(key string) string {
		if value, exists := params[key]; exists {
			return fmt.Sprintf("%v", value)
		}
		return ""
	})
	return rendered, true
}

// RenderOperationLogContent renders a stable operation action for storage or
// API consumers. Unknown actions remain readable as their action identifier.
func RenderOperationLogContent(action string, params map[string]interface{}, language string) string {
	if rendered, ok := renderOperationLogContent(action, params, language); ok {
		return rendered
	}
	return action
}

func renderNewAPIErrorLogContent(content string, errorCode string, statusCode int, language string) (string, bool) {
	summaryText, ok := newAPIErrorSummaries[errorCode]
	if !ok {
		return "", false
	}
	summary := localizedText(summaryText, language)
	detail := strings.TrimSpace(content)
	if matches := statusCodeSuffixPattern.FindStringSubmatch(detail); len(matches) > 0 {
		detail = statusCodeSuffixPattern.ReplaceAllString(detail, "")
		if statusCode == 0 {
			statusCode, _ = strconv.Atoi(matches[1])
		}
	}
	if matches := statusCodePrefixPattern.FindStringSubmatch(detail); len(matches) > 0 {
		detail = strings.TrimSpace(statusCodePrefixPattern.ReplaceAllString(detail, ""))
		if statusCode == 0 {
			statusCode, _ = strconv.Atoi(matches[1])
		}
	}

	if detail == "" || detail == errorCode || detail == summaryText.ZH || detail == summaryText.EN {
		detail = ""
	}
	if detail != "" {
		if NormalizeLogLanguage(language) == LogLanguageEN {
			summary += "; Original detail: " + detail
		} else {
			summary += "；原始详情：" + detail
		}
	}
	if statusCode > 0 {
		summary = fmt.Sprintf("status_code=%d, %s", statusCode, summary)
	}
	return summary, true
}
