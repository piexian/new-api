/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { api } from '@/lib/api'

// ============================================================================
// Types
// ============================================================================

export type ApiResponse<T> = {
  success: boolean
  message: string
  data: T
}

export type PageData<T> = {
  page: number
  page_size: number
  total: number
  items: T[]
}

export type RiskLiveSource = 'probe_guard' | 'error_ban'
export type RiskLiveDimension = 'ip' | 'user' | 'both'
export type RiskLiveStatus =
  | 'observing'
  | 'near_threshold'
  | 'threshold_reached'

export type RiskLiveRuleSummary = {
  source: RiskLiveSource
  rule_id: string
  rule_name: string
  enabled: boolean
  parent_enabled: boolean
  system: boolean
  dry_run: boolean
  dimension: RiskLiveDimension
  threshold: number
  window_seconds: number
  active_targets: number
  near_threshold_targets: number
  triggered_targets: number
  max_progress_percent: number
  last_seen_at: number
}

export type RiskLiveTarget = {
  id: string
  source: RiskLiveSource
  rule_id: string
  rule_name: string
  dimension: Exclude<RiskLiveDimension, 'both'>
  target: string
  user_id: number
  username: string
  context: string
  current_count: number
  threshold: number
  progress_percent: number
  window_seconds: number
  remaining_seconds: number
  last_seen_at: number
  expires_at: number
  status: RiskLiveStatus
  members: string[]
}

// Probe Guard types
export type ProbeGuardBanDimension = 'ip' | 'user' | 'both'

export type ProbeGuardConfig = {
  enabled: boolean
  dry_run: boolean
  window_seconds: number
  distinct_model_count: number
  ban_dimension: ProbeGuardBanDimension
  first_ip_ban_minutes: number
  second_ip_ban_minutes: number
  permanent_offense_count: number
  offense_dedupe_seconds: number
  whitelist_user_ids: string
  whitelist_groups: string[]
  user_ban_reason: string
  notify_user_enabled: boolean
  notify_admin_enabled: boolean
  appeal_hint: string
  tiny_request_enabled: boolean
  tiny_max_prompt_tokens: number
  tiny_repeat_count: number
  tiny_max_shape_count: number
  slow_scan_enabled: boolean
  slow_scan_window_seconds: number
  slow_scan_distinct_model_count: number
  scan_excluded_token_groups: string[]
  slow_scan_excluded_token_groups: string[]
  tiny_excluded_token_groups: string[]
}

function normalizeProbeGuardConfig(data: ProbeGuardConfig): ProbeGuardConfig {
  return {
    ...data,
    ban_dimension: data.ban_dimension || 'ip',
    whitelist_groups: data.whitelist_groups ?? [],
    tiny_request_enabled: data.tiny_request_enabled ?? false,
    tiny_max_prompt_tokens: data.tiny_max_prompt_tokens ?? 200,
    tiny_repeat_count: data.tiny_repeat_count ?? 8,
    tiny_max_shape_count: data.tiny_max_shape_count ?? 3,
    slow_scan_enabled: data.slow_scan_enabled ?? false,
    slow_scan_window_seconds: data.slow_scan_window_seconds ?? 3600,
    slow_scan_distinct_model_count: data.slow_scan_distinct_model_count ?? 20,
    scan_excluded_token_groups: data.scan_excluded_token_groups ?? [],
    slow_scan_excluded_token_groups: data.slow_scan_excluded_token_groups ?? [],
    tiny_excluded_token_groups: data.tiny_excluded_token_groups ?? [],
  }
}

export type ProbeIPOffense = {
  id: number
  target_ip: string
  last_user_id: number
  offense_count: number
  last_offense_at: number
  last_models: string
  created_at: number
  updated_at: number
}

export type ProbeUserOffense = {
  id: number
  user_id: number
  offense_count: number
  last_offense_at: number
  last_ip: string
  last_models: string
  created_at: number
  updated_at: number
}

export type ProbeGuardStats = {
  total_ip_states: number
  total_user_states: number
  total_offenses: number
  recent_offenses: number
}

// Error Ban types
export type ErrorBanRule = {
  id: string
  name: string
  pattern: string
  keywords: string[]
  error_codes: string[]
  enabled: boolean
  count_retries: boolean
  dimension: '' | 'ip' | 'user'
  threshold: number
  reason_template: string
  tiers: ErrorBanTier[]
  excluded_token_groups: string[]
}

export type ErrorBanTier = {
  offense_count: number
  action: 'temp_ip_ban' | 'perm_ip_ban' | 'disable_user' | 'both'
  duration_minutes: number
  reason_suffix: string
}

export type ErrorBanConfig = {
  enabled: boolean
  dry_run: boolean
  window_seconds: number
  default_dimension: 'ip' | 'user'
  default_reason_template: string
  notify_user_enabled: boolean
  notify_admin_enabled: boolean
  appeal_hint: string
  whitelist_user_ids: string
  whitelist_groups: string[]
  exclude_status_codes: number[]
  rules: ErrorBanRule[]
  tiers: ErrorBanTier[]
}

export type ErrorBanIPState = {
  id: number
  target_ip: string
  rule_id: string
  offense_count: number
  window_count: number
  window_start: number
  last_error: string
  last_offense_at: number
  created_at: number
  updated_at: number
}

export type ErrorBanUserState = {
  id: number
  user_id: number
  rule_id: string
  offense_count: number
  window_count: number
  window_start: number
  last_error: string
  last_offense_at: number
  created_at: number
  updated_at: number
}

export type ErrorBanStats = {
  total_ip_states: number
  total_user_states: number
  total_offenses: number
  active_rules: number
}

export type RuleTestResult = {
  valid: boolean
  matched: boolean
  error?: string
}

// Ban Log types
export type RiskBanLog = {
  id: number
  dimension: 'ip' | 'user'
  target_ip: string
  user_id: number
  username: string
  source: 'probe_guard' | 'error_ban' | 'ip_middleware' | 'manual'
  rule_id: string
  rule_name: string
  action: 'temp_ip_ban' | 'perm_ip_ban' | 'disable_user' | 'both'
  duration_minutes: number
  is_permanent: boolean
  unban_at: number
  offense_count: number
  reason: string
  error_sample: string
  models: string
  operator_id: number
  dry_run: boolean
  created_at: number
}

export type BanLogStats = {
  total: number
  dry_run_count: number
  permanent: number
  today: number
  by_dimension: Record<string, number>
  by_source: Record<string, number>
}

export type BanLogFilters = {
  p?: number
  page_size?: number
  dimension?: string
  source?: string
  keyword?: string
  dry_run?: string
  start_at?: number
  end_at?: number
}

export type MultiAccountRiskLevel = 'high' | 'medium' | 'low'

export type MultiAccountOAuthIdentity = {
  provider_key: string
  provider_name: string
  provider_user_id: string
}

export type MultiAccountUser = {
  id: number
  username: string
  email: string
  github_id: string
  oauth_identities: MultiAccountOAuthIdentity[]
  role: number
  status: number
  disable_reason: string
  disabled_until: number
  deleted: boolean
  created_at: number
  last_login_at: number
  can_ban: boolean
  checkin_watch_status: '' | 'watching' | 'locked'
  session_risk_banned: boolean
  in_shared_session: boolean
}

export type MultiAccountEvidence = {
  type: 'github_email_conflict' | 'shared_ip_user_agent'
  email: string
  ip: string
  user_agent: string
  user_ids: number[]
  hit_count: number
  first_seen_at: number
  last_seen_at: number
}

export type MultiAccountCluster = {
  id: string
  rank: number
  risk_score: number
  risk_level: MultiAccountRiskLevel
  accounts: MultiAccountUser[]
  evidence: MultiAccountEvidence[]
  last_seen_at: number
}

export type MultiAccountStats = {
  total_clusters: number
  high_risk_clusters: number
  related_accounts: number
  email_conflicts: number
  shared_environments: number
}

export type MultiAccountPageData = PageData<MultiAccountCluster> & {
  stats: MultiAccountStats
}

const skipBusinessErrorConfig = {
  skipBusinessError: true,
} as Record<string, unknown>

function normalizePageResponse<T>(
  response: ApiResponse<PageData<T>>,
  normalizeItem: (item: T) => T
): ApiResponse<PageData<T>> {
  if (!response.data) return response

  return {
    ...response,
    data: {
      ...response.data,
      items: (response.data.items ?? []).map(normalizeItem),
    },
  }
}

function normalizeProbeIPOffense(item: ProbeIPOffense): ProbeIPOffense {
  return {
    ...item,
    target_ip: item.target_ip ?? '',
    last_models: item.last_models ?? '',
  }
}

function normalizeProbeUserOffense(item: ProbeUserOffense): ProbeUserOffense {
  return {
    ...item,
    last_ip: item.last_ip ?? '',
    last_models: item.last_models ?? '',
  }
}

function normalizeErrorBanIPState(item: ErrorBanIPState): ErrorBanIPState {
  return {
    ...item,
    target_ip: item.target_ip ?? '',
    rule_id: item.rule_id ?? '',
    last_error: item.last_error ?? '',
  }
}

function normalizeErrorBanUserState(
  item: ErrorBanUserState
): ErrorBanUserState {
  return {
    ...item,
    rule_id: item.rule_id ?? '',
    last_error: item.last_error ?? '',
  }
}

function normalizeRiskBanLog(log: RiskBanLog): RiskBanLog {
  return {
    ...log,
    target_ip: log.target_ip ?? '',
    username: log.username ?? '',
    rule_id: log.rule_id ?? '',
    rule_name: log.rule_name ?? '',
    reason: log.reason ?? '',
    error_sample: log.error_sample ?? '',
    models: log.models ?? '',
  }
}

function normalizeRiskLiveTarget(target: RiskLiveTarget): RiskLiveTarget {
  return {
    ...target,
    rule_name: target.rule_name ?? '',
    target: target.target ?? '',
    username: target.username ?? '',
    context: target.context ?? '',
    members: target.members ?? [],
  }
}

// ============================================================================
// Live Progress API
// ============================================================================

export async function getRiskLiveRules(): Promise<
  ApiResponse<RiskLiveRuleSummary[]>
> {
  const res = await api.get('/api/risk/live-progress/rules')
  const response = res.data as ApiResponse<RiskLiveRuleSummary[]>
  return {
    ...response,
    data: response.data ?? [],
  }
}

export async function getRiskLiveTargets(params: {
  source: RiskLiveSource
  rule_id: string
  dimension?: Exclude<RiskLiveDimension, 'both'> | ''
  p?: number
  page_size?: number
  keyword?: string
}): Promise<ApiResponse<PageData<RiskLiveTarget>>> {
  const res = await api.get('/api/risk/live-progress/targets', {
    params: {
      ...params,
      dimension: params.dimension || undefined,
      keyword: params.keyword || undefined,
    },
  })
  return normalizePageResponse(res.data, normalizeRiskLiveTarget)
}

export async function toggleRiskLiveRule(data: {
  source: RiskLiveSource
  rule_id: string
  enabled: boolean
}): Promise<ApiResponse<typeof data>> {
  const res = await api.patch(
    '/api/risk/live-progress/rules/enabled',
    data,
    skipBusinessErrorConfig
  )
  return res.data
}

// ============================================================================
// Probe Guard API
// ============================================================================

export async function getProbeGuardConfig(): Promise<
  ApiResponse<ProbeGuardConfig>
> {
  const res = await api.get('/api/risk/probe-guard/config')
  const response = res.data as ApiResponse<ProbeGuardConfig>
  return response.data
    ? {
        ...response,
        data: normalizeProbeGuardConfig(response.data),
      }
    : response
}

export async function updateProbeGuardConfig(
  data: ProbeGuardConfig
): Promise<ApiResponse<ProbeGuardConfig>> {
  const res = await api.put(
    '/api/risk/probe-guard/config',
    data,
    skipBusinessErrorConfig
  )
  const response = res.data as ApiResponse<ProbeGuardConfig>
  return response.data
    ? {
        ...response,
        data: normalizeProbeGuardConfig(response.data),
      }
    : response
}

export async function getProbeGuardIPOffenses(
  params: { p?: number; page_size?: number; keyword?: string } = {}
): Promise<ApiResponse<PageData<ProbeIPOffense>>> {
  const { p = 1, page_size = 10, keyword = '' } = params
  const res = await api.get('/api/risk/probe-guard/ip-offenses', {
    params: { p, page_size, keyword: keyword || undefined },
  })
  return normalizePageResponse(res.data, normalizeProbeIPOffense)
}

export async function getProbeGuardUserOffenses(
  params: { p?: number; page_size?: number; keyword?: string } = {}
): Promise<ApiResponse<PageData<ProbeUserOffense>>> {
  const { p = 1, page_size = 10, keyword = '' } = params
  const res = await api.get('/api/risk/probe-guard/user-offenses', {
    params: { p, page_size, keyword: keyword || undefined },
  })
  return normalizePageResponse(res.data, normalizeProbeUserOffense)
}

export async function resetProbeGuardIPOffense(
  ip: string
): Promise<ApiResponse<null>> {
  const res = await api.post(`/api/risk/probe-guard/ip-offenses/${ip}/reset`)
  return res.data
}

export async function unbanProbeGuardUser(
  id: number
): Promise<ApiResponse<null>> {
  const res = await api.post(`/api/risk/probe-guard/user-offenses/${id}/unban`)
  return res.data
}

export async function getProbeGuardStats(): Promise<
  ApiResponse<ProbeGuardStats>
> {
  const res = await api.get('/api/risk/probe-guard/stats')
  return res.data
}

// ============================================================================
// Error Ban API
// ============================================================================

function normalizeErrorBanConfig(data: ErrorBanConfig): ErrorBanConfig {
  const legacyTiers = data.tiers ?? []
  return {
    ...data,
    whitelist_groups: data.whitelist_groups ?? [],
    exclude_status_codes: data.exclude_status_codes ?? [],
    rules: (data.rules ?? []).map((rule) => ({
      ...rule,
      name: rule.name ?? '',
      pattern: rule.pattern ?? '',
      keywords: rule.keywords ?? [],
      error_codes: rule.error_codes ?? [],
      count_retries: rule.count_retries ?? false,
      reason_template: rule.reason_template ?? '',
      excluded_token_groups: rule.excluded_token_groups ?? [],
      tiers: (rule.tiers?.length ? rule.tiers : legacyTiers).map((tier) => ({
        ...tier,
        reason_suffix: tier.reason_suffix ?? '',
      })),
    })),
    tiers: legacyTiers,
  }
}

export async function getErrorBanConfig(): Promise<
  ApiResponse<ErrorBanConfig>
> {
  const res = await api.get('/api/risk/error-ban/config')
  const response = res.data as ApiResponse<ErrorBanConfig>
  return response.data
    ? { ...response, data: normalizeErrorBanConfig(response.data) }
    : response
}

export async function updateErrorBanConfig(
  data: ErrorBanConfig
): Promise<ApiResponse<ErrorBanConfig>> {
  const res = await api.put(
    '/api/risk/error-ban/config',
    data,
    skipBusinessErrorConfig
  )
  const response = res.data as ApiResponse<ErrorBanConfig>
  return response.data
    ? { ...response, data: normalizeErrorBanConfig(response.data) }
    : response
}

export async function testErrorBanRule(data: {
  pattern: string
  keywords: string[]
  error_codes: string[]
  sample_text: string
  error_code: string
}): Promise<ApiResponse<RuleTestResult>> {
  const res = await api.post(
    '/api/risk/error-ban/rules/test',
    data,
    skipBusinessErrorConfig
  )
  return res.data
}

export async function getErrorBanIPStates(
  params: { p?: number; page_size?: number; keyword?: string } = {}
): Promise<ApiResponse<PageData<ErrorBanIPState>>> {
  const { p = 1, page_size = 10, keyword = '' } = params
  const res = await api.get('/api/risk/error-ban/ip-states', {
    params: { p, page_size, keyword: keyword || undefined },
  })
  return normalizePageResponse(res.data, normalizeErrorBanIPState)
}

export async function getErrorBanUserStates(
  params: { p?: number; page_size?: number; keyword?: string } = {}
): Promise<ApiResponse<PageData<ErrorBanUserState>>> {
  const { p = 1, page_size = 10, keyword = '' } = params
  const res = await api.get('/api/risk/error-ban/user-states', {
    params: { p, page_size, keyword: keyword || undefined },
  })
  return normalizePageResponse(res.data, normalizeErrorBanUserState)
}

export async function resetErrorBanIPState(
  ip: string
): Promise<ApiResponse<null>> {
  const res = await api.post(`/api/risk/error-ban/ip-states/${ip}/reset`)
  return res.data
}

export async function resetErrorBanUserState(
  id: number
): Promise<ApiResponse<null>> {
  const res = await api.post(`/api/risk/error-ban/user-states/${id}/reset`)
  return res.data
}

export async function getErrorBanStats(): Promise<ApiResponse<ErrorBanStats>> {
  const res = await api.get('/api/risk/error-ban/stats')
  return res.data
}

// ============================================================================
// Ban Logs API
// ============================================================================

export async function getRiskBanLogs(
  filters: BanLogFilters = {}
): Promise<ApiResponse<PageData<RiskBanLog>>> {
  const {
    p = 1,
    page_size = 10,
    dimension = '',
    source = '',
    keyword = '',
    dry_run = '',
    start_at,
    end_at,
  } = filters
  const params: Record<string, string | number | undefined> = {
    p,
    page_size,
  }
  if (dimension) params.dimension = dimension
  if (source) params.source = source
  if (keyword) params.keyword = keyword
  if (dry_run) params.dry_run = dry_run
  if (start_at) params.start_at = start_at
  if (end_at) params.end_at = end_at
  const res = await api.get('/api/risk/ban-logs', { params })
  return normalizePageResponse(res.data, normalizeRiskBanLog)
}

export async function getRiskBanLog(
  id: number
): Promise<ApiResponse<RiskBanLog>> {
  const res = await api.get(`/api/risk/ban-logs/${id}`)
  const response = res.data as ApiResponse<RiskBanLog>
  return response.data
    ? { ...response, data: normalizeRiskBanLog(response.data) }
    : response
}

export async function getRiskBanLogStats(): Promise<ApiResponse<BanLogStats>> {
  const res = await api.get('/api/risk/ban-logs/stats')
  const response = res.data as ApiResponse<BanLogStats>
  return response.data
    ? {
        ...response,
        data: {
          ...response.data,
          by_dimension: response.data.by_dimension ?? {},
          by_source: response.data.by_source ?? {},
        },
      }
    : response
}

// ============================================================================
// Multi-account API
// ============================================================================

function normalizeMultiAccountCluster(
  cluster: MultiAccountCluster
): MultiAccountCluster {
  return {
    ...cluster,
    accounts: (cluster.accounts ?? []).map(normalizeMultiAccountUser),
    evidence: (cluster.evidence ?? []).map((item) => ({
      ...item,
      email: item.email ?? '',
      ip: item.ip ?? '',
      user_agent: item.user_agent ?? '',
      user_ids: item.user_ids ?? [],
    })),
  }
}

function normalizeMultiAccountUser(
  account: MultiAccountUser
): MultiAccountUser {
  return {
    ...account,
    username: account.username ?? '',
    email: account.email ?? '',
    github_id: account.github_id ?? '',
    oauth_identities: account.oauth_identities ?? [],
    disable_reason: account.disable_reason ?? '',
    checkin_watch_status: account.checkin_watch_status ?? '',
    session_risk_banned: account.session_risk_banned ?? false,
    in_shared_session: account.in_shared_session ?? false,
  }
}

export async function getMultiAccountClusters(
  params: { p?: number; page_size?: number; keyword?: string } = {}
): Promise<ApiResponse<MultiAccountPageData>> {
  const { p = 1, page_size = 10, keyword = '' } = params
  const res = await api.get('/api/risk/multi-account', {
    params: { p, page_size, keyword: keyword || undefined },
  })
  const response = res.data as ApiResponse<MultiAccountPageData>
  if (!response.data) return response
  return {
    ...response,
    data: {
      ...response.data,
      items: (response.data.items ?? []).map(normalizeMultiAccountCluster),
      stats: response.data.stats ?? {
        total_clusters: 0,
        high_risk_clusters: 0,
        related_accounts: 0,
        email_conflicts: 0,
        shared_environments: 0,
      },
    },
  }
}

export async function banMultiAccountUser(
  id: number,
  data: { reason: string; duration_minutes: number }
): Promise<ApiResponse<MultiAccountUser>> {
  const res = await api.post(
    `/api/risk/multi-account/users/${id}/ban`,
    data,
    skipBusinessErrorConfig
  )
  const response = res.data as ApiResponse<MultiAccountUser>
  return response.data
    ? { ...response, data: normalizeMultiAccountUser(response.data) }
    : response
}

export async function passMultiAccountReview(data: {
  user_ids: number[]
  note: string
  last_seen_at: number
}): Promise<ApiResponse<null>> {
  const res = await api.post(
    '/api/risk/multi-account/clusters/pass',
    data,
    skipBusinessErrorConfig
  )
  return res.data
}

// ============================================================================
// Checkin Risk API
// ============================================================================

export type CheckinRiskWatchStatus = 'watching' | 'locked' | 'released'

export type CheckinRiskWatch = {
  id: number
  user_id: number
  username: string
  status: CheckinRiskWatchStatus
  streak_days: number
  avg_calls: number
  avg_quota: number
  avg_awarded: number
  reason: string
  released_by: number
  released_note: string
  released_at: number
  created_at: number
  updated_at: number
}

export type CheckinDailyContrast = {
  date: string
  quota_awarded: number
  is_makeup: boolean
  calls: number
  quota: number
}

function normalizeCheckinRiskWatch(item: CheckinRiskWatch): CheckinRiskWatch {
  return {
    ...item,
    username: item.username ?? '',
    reason: item.reason ?? '',
    released_note: item.released_note ?? '',
  }
}

export async function getCheckinRiskWatches(
  params: { p?: number; page_size?: number; status?: string } = {}
): Promise<ApiResponse<PageData<CheckinRiskWatch>>> {
  const { p = 1, page_size = 10, status = '' } = params
  const res = await api.get('/api/checkin_risk/', {
    params: { p, page_size, status: status || undefined },
  })
  return normalizePageResponse(res.data, normalizeCheckinRiskWatch)
}

export async function getCheckinRiskContrast(
  userId: number,
  days = 30
): Promise<ApiResponse<CheckinDailyContrast[]>> {
  const res = await api.get(`/api/checkin_risk/${userId}/contrast`, {
    params: { days },
  })
  const response = res.data as ApiResponse<CheckinDailyContrast[]>
  return {
    ...response,
    data: response.data ?? [],
  }
}

export async function releaseCheckinRiskWatch(
  userId: number,
  note: string
): Promise<ApiResponse<null>> {
  const res = await api.post(
    `/api/checkin_risk/${userId}/release`,
    { note },
    skipBusinessErrorConfig
  )
  return res.data
}

// ============================================================================
// Session Risk API
// ============================================================================

export type SessionRiskKind = 'all' | 'session' | 'cache'

export type SessionRiskConfig = {
  notify_ip_collateral_user: boolean
  notify_ip_collateral_admin: boolean
  session_recording_enabled: boolean
}

export type SessionRiskUserRef = {
  user_id: number
  username: string
  request_count: number
  disabled?: boolean
}

export type SessionRiskTokenRef = {
  token_id: number
  token_name: string
  user_id: number
  username: string
  request_count: number
}

export type SessionRiskPassInfo = {
  id: number
  identifier: string
  identifier_hash: string
  kind: string
  retrigger_on_new_user: boolean
  approved_user_ids: number[]
  operator_id: number
  operator_username?: string
  note: string
  created_at: number
  updated_at: number
}

export type SessionRiskItem = {
  kind: string
  identifier: string
  identifier_hash?: string
  sources: string[]
  user_count: number
  token_count: number
  request_count: number
  error_count: number
  quota: number
  first_seen_at: number
  last_seen_at: number
  users: SessionRiskUserRef[]
  tokens: SessionRiskTokenRef[]
  ips: string[]
  pass_info?: SessionRiskPassInfo | null
  new_user_ids?: number[]
}

export type SessionRiskPageData = {
  page: number
  page_size: number
  total: number
  items: SessionRiskItem[]
  start: number
  end: number
}

function normalizeSessionRiskPassInfo(
  item: SessionRiskPassInfo
): SessionRiskPassInfo {
  return {
    ...item,
    identifier: item.identifier ?? '',
    identifier_hash: item.identifier_hash ?? '',
    kind: item.kind || 'all',
    retrigger_on_new_user: item.retrigger_on_new_user ?? false,
    approved_user_ids: item.approved_user_ids ?? [],
    operator_username: item.operator_username ?? '',
    note: item.note ?? '',
  }
}

function normalizeSessionRiskItem(item: SessionRiskItem): SessionRiskItem {
  return {
    ...item,
    sources: item.sources ?? [],
    users: (item.users ?? []).map((user) => ({
      ...user,
      disabled: user.disabled ?? false,
    })),
    tokens: item.tokens ?? [],
    ips: item.ips ?? [],
    pass_info: item.pass_info
      ? normalizeSessionRiskPassInfo(item.pass_info)
      : null,
    new_user_ids: item.new_user_ids ?? [],
  }
}

export async function getSessionRiskConfig(): Promise<
  ApiResponse<SessionRiskConfig>
> {
  const res = await api.get('/api/risk/session/config')
  return res.data
}

export async function updateSessionRiskRecording(
  enabled: boolean
): Promise<ApiResponse<SessionRiskConfig>> {
  const res = await api.put(
    '/api/risk/session/config',
    { session_recording_enabled: enabled },
    skipBusinessErrorConfig
  )
  return res.data
}

export async function getSharedSessions(
  params: {
    kind?: SessionRiskKind
    p?: number
    page_size?: number
    keyword?: string
    start_timestamp?: number
    end_timestamp?: number
    include_disabled?: boolean
    include_passed?: boolean
  } = {}
): Promise<ApiResponse<SessionRiskPageData>> {
  const {
    kind = 'all',
    p = 1,
    page_size = 10,
    keyword = '',
    start_timestamp,
    end_timestamp,
    include_disabled = false,
    include_passed = false,
  } = params
  const res = await api.get('/api/risk/session/shared', {
    params: {
      kind,
      p,
      page_size,
      keyword: keyword || undefined,
      start_timestamp: start_timestamp || undefined,
      end_timestamp: end_timestamp || undefined,
      include_disabled: include_disabled ? 'true' : undefined,
      include_passed: include_passed ? 'true' : undefined,
    },
  })
  const response = res.data as ApiResponse<SessionRiskPageData>
  if (!response.data) return response
  return {
    ...response,
    data: {
      ...response.data,
      items: (response.data.items ?? []).map(normalizeSessionRiskItem),
    },
  }
}

export async function banSharedSessionUsers(data: {
  kind: SessionRiskKind
  identifier: string
  start: number
  end: number
  user_ids: number[]
  reason: string
  duration_minutes: number
}): Promise<
  ApiResponse<{
    total_users: number
    success: number
    failures: Array<{ id: number; message: string }>
  }>
> {
  const res = await api.post(
    '/api/risk/session/shared/ban-users',
    data,
    skipBusinessErrorConfig
  )
  return res.data
}

export async function getSessionRiskPasses(
  params: {
    p?: number
    page_size?: number
    keyword?: string
  } = {}
): Promise<ApiResponse<PageData<SessionRiskPassInfo>>> {
  const { p = 1, page_size = 10, keyword = '' } = params
  const res = await api.get('/api/risk/session/passes', {
    params: {
      p,
      page_size,
      keyword: keyword || undefined,
    },
  })
  return normalizePageResponse(res.data, normalizeSessionRiskPassInfo)
}

export async function passSharedSession(data: {
  identifier: string
  kind: SessionRiskKind
  note: string
  retrigger_on_new_user: boolean
  user_ids?: number[]
}): Promise<ApiResponse<SessionRiskPassInfo>> {
  const res = await api.post(
    '/api/risk/session/shared/pass',
    data,
    skipBusinessErrorConfig
  )
  const response = res.data as ApiResponse<SessionRiskPassInfo>
  return response.data
    ? {
        ...response,
        data: normalizeSessionRiskPassInfo(response.data),
      }
    : response
}

export async function deleteSessionRiskPass(
  id: number
): Promise<ApiResponse<null>> {
  const res = await api.delete(
    `/api/risk/session/passes/${id}`,
    skipBusinessErrorConfig
  )
  return res.data
}
