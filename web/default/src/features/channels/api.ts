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
import { getGroups as getUserGroups } from '@/features/users/api'
import { api, type ApiRequestConfig } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { InferenceStatus } from './lib/inference-status'
import type { KimiCodeRegion } from './lib/kimicode'
import type { ChannelProtocolSupportInfo } from './lib/protocol-support'
import type {
  AddChannelRequest,
  BatchDeleteParams,
  BatchSetTagParams,
  Channel,
  ChannelBalanceResponse,
  ChannelOpsResponse,
  ChannelTestResponse,
  CopyChannelParams,
  CopyChannelResponse,
  FetchModelsResponse,
  GetChannelResponse,
  GetChannelsParams,
  GetChannelsResponse,
  MultiKeyManageParams,
  MultiKeyStatusResponse,
  SearchChannelsParams,
  SearchChannelsResponse,
  TagOperationParams,
} from './types'

const channelActionConfig = (
  config: ApiRequestConfig = {}
): ApiRequestConfig => ({
  ...config,
  skipBusinessError: true,
  skipErrorHandler: true,
})

export async function getInferenceStatus(
  channelId: number,
  provider: 'vllm' | 'sglang',
  signal?: AbortSignal
): Promise<InferenceStatus> {
  const response = await api.get<{ success: boolean; data: InferenceStatus }>(
    `/api/channel/${channelId}/${provider}/status`,
    { signal, disableDuplicate: true }
  )
  return requireServerSuccess(response.data).data
}

export type CodexUsageResponse = {
  success: boolean
  message?: string
  upstream_status?: number
  data?: Record<string, unknown>
}

export type CodexResetCreditsResponse = CodexUsageResponse

export type CodexUsageResetResponse = CodexUsageResponse

export type KimiQuotaUsageEntry = {
  used_ratio: number
  reset_time?: string
  kimi_ratio?: number
  code_ratio?: number
}

export type KimiQuotaUsages = {
  limit_5h?: KimiQuotaUsageEntry
  limit_7d?: KimiQuotaUsageEntry
  limit_month_total?: KimiQuotaUsageEntry
}

export type KimiExtraUsage = {
  enabled?: boolean
  balance_cents: number
  total_cents: number
  monthly_charge_limit_enabled: boolean
  monthly_charge_limit_cents: number
  monthly_used_cents: number
  currency: string
}

export type ChannelPlanUsageResponse = {
  success: boolean
  message?: string
  multi_key?: boolean
  key_index?: number
  key_count?: number
  key_label?: string
  key_status?: number
  disabled_reason?: string
  disabled_time?: number
  upstream_status?: number
  request_url?: string
  usages?: KimiQuotaUsages
  extra_usage?: KimiExtraUsage
  auth_required?: boolean
  jwt_expires_at?: number
  jwt_expired?: boolean
  data?: unknown
}

export type CodexCredentialRefreshResponse = {
  success: boolean
  message?: string
  data?: {
    expires_at?: string
    last_refresh?: string
    account_id?: string
    email?: string
    channel_id?: number
    channel_type?: number
    channel_name?: string
  }
}

// ============================================================================
// Base Channel CRUD Operations
// ============================================================================

/**
 * Get paginated list of channels
 */
export async function getChannels(
  params: GetChannelsParams = {}
): Promise<GetChannelsResponse> {
  const res = await api.get('/api/channel', { params })
  return res.data
}

/**
 * Search channels with filters
 */
export async function searchChannels(
  params: SearchChannelsParams
): Promise<SearchChannelsResponse> {
  const res = await api.get('/api/channel/search', { params })
  return res.data
}

/**
 * Get single channel by ID
 */
export async function getChannel(id: number): Promise<GetChannelResponse> {
  const res = await api.get(`/api/channel/${id}`)
  return res.data
}

/**
 * Get channel operations summary for administrators
 */
export async function getChannelOps(): Promise<ChannelOpsResponse> {
  const res = await api.get('/api/channel/ops', channelActionConfig())
  return res.data
}

/**
 * Create new channel(s)
 * Supports single, batch, and multi-key modes
 */
export async function createChannel(
  data: AddChannelRequest
): Promise<{ success: boolean; message?: string }> {
  const res = await api.post('/api/channel', data, channelActionConfig())
  return res.data
}

/**
 * Update existing channel
 */
export async function updateChannel(
  id: number,
  data: Partial<Channel>
): Promise<{ success: boolean; message?: string; data?: Channel }> {
  const res = await api.put(
    '/api/channel/',
    { id, ...data },
    channelActionConfig()
  )
  return res.data
}

/**
 * Update channel enabled/disabled status.
 */
export async function updateChannelStatus(
  id: number,
  status: number
): Promise<{ success: boolean; message?: string; data?: boolean }> {
  const res = await api.post(
    `/api/channel/${id}/status`,
    { status },
    channelActionConfig()
  )
  return res.data
}

export async function convertChannelToMultiKey(
  id: number
): Promise<{ success: boolean; message?: string }> {
  const res = await api.post(
    `/api/channel/${id}/convert_multi_key`,
    {},
    channelActionConfig()
  )
  return res.data
}

/**
 * Batch update channel enabled/disabled status.
 */
export async function batchUpdateChannelStatus(
  ids: number[],
  status: number
): Promise<{ success: boolean; message?: string; data?: number }> {
  const res = await api.post(
    '/api/channel/status/batch',
    { ids, status },
    channelActionConfig()
  )
  return res.data
}

/**
 * Delete single channel
 */
export async function deleteChannel(
  id: number
): Promise<{ success: boolean; message?: string }> {
  const res = await api.delete(`/api/channel/${id}`, channelActionConfig())
  return res.data
}

/**
 * Batch delete channels
 */
export async function batchDeleteChannels(
  data: BatchDeleteParams
): Promise<{ success: boolean; message?: string; data?: number }> {
  const res = await api.post('/api/channel/batch', data, channelActionConfig())
  return res.data
}

/**
 * Batch set tag for channels
 */
export async function batchSetChannelTag(
  data: BatchSetTagParams
): Promise<{ success: boolean; message?: string; data?: number }> {
  const res = await api.post(
    '/api/channel/batch/tag',
    data,
    channelActionConfig()
  )
  return res.data
}

// ============================================================================
// Channel Operations
// ============================================================================

/**
 * Test channel connectivity
 */
export async function testChannel(
  id: number,
  params?: { model?: string; endpoint_type?: string; stream?: boolean }
): Promise<ChannelTestResponse> {
  const res = await api.get(
    `/api/channel/test/${id}`,
    channelActionConfig({ params })
  )
  return res.data
}

/**
 * Update channel balance
 */
export async function updateChannelBalance(
  id: number
): Promise<ChannelBalanceResponse> {
  const res = await api.get(
    `/api/channel/update_balance/${id}`,
    channelActionConfig()
  )
  return res.data
}

/**
 * Protocol defaults and lock state for a channel that is being edited (type or
 * base URL may not be saved yet). The backend owns the defaults matrix.
 */
export async function resolveChannelProtocolSupport(data: {
  type: number
  base_url?: string | null
  setting: {
    zcode_mode_enabled?: boolean
    upstream_openai_compat_enabled?: boolean
  }
}): Promise<ChannelProtocolSupportInfo> {
  const res = await api.post('/api/channel/protocol_support/resolve', {
    type: data.type,
    base_url: data.base_url ?? '',
    setting: data.setting,
  })
  return requireServerSuccess(
    res.data as { success: boolean; data: ChannelProtocolSupportInfo }
  ).data
}

/**
 * Fetch available models from upstream provider
 */
export async function fetchUpstreamModels(
  id: number
): Promise<FetchModelsResponse> {
  const res = await api.get(
    `/api/channel/fetch_models/${id}`,
    channelActionConfig()
  )
  return res.data
}

/**
 * Copy/clone a channel
 */
export async function copyChannel(
  id: number,
  params: CopyChannelParams = {}
): Promise<CopyChannelResponse> {
  const res = await api.post(
    `/api/channel/copy/${id}`,
    null,
    channelActionConfig({ params })
  )
  return res.data
}

/**
 * Fix channel abilities
 */
export async function fixChannelAbilities(): Promise<{
  success: boolean
  message?: string
  data?: { success: number; fails: number }
}> {
  const res = await api.post(
    '/api/channel/fix',
    undefined,
    channelActionConfig()
  )
  return res.data
}

/**
 * Delete all disabled channels
 */
export async function deleteDisabledChannels(): Promise<{
  success: boolean
  message?: string
  data?: number
}> {
  const res = await api.delete('/api/channel/disabled', channelActionConfig())
  return res.data
}

/**
 * Get channel key (requires 2FA verification)
 */
export async function getChannelKey(
  id: number,
  code?: string
): Promise<{ success: boolean; message?: string; data?: { key: string } }> {
  const payload = code ? { code } : undefined
  const res = await api.post(
    `/api/channel/${id}/key`,
    payload,
    channelActionConfig()
  )
  return res.data
}

// ============================================================================
// Codex Channel Operations
// ============================================================================

export async function refreshCodexCredential(
  channelId: number
): Promise<CodexCredentialRefreshResponse> {
  const res = await api.post(
    `/api/channel/${channelId}/codex/refresh`,
    {},
    channelActionConfig()
  )
  return res.data
}

export async function getCodexUsage(
  channelId: number
): Promise<CodexUsageResponse> {
  const res = await api.get(
    `/api/channel/${channelId}/codex/usage`,
    channelActionConfig({ disableDuplicate: true })
  )
  return res.data
}

export async function getCodexResetCredits(
  channelId: number
): Promise<CodexResetCreditsResponse> {
  const res = await api.get(
    `/api/channel/${channelId}/codex/usage/reset-credits`,
    channelActionConfig({ disableDuplicate: true })
  )
  return res.data
}

export async function resetCodexUsage(
  channelId: number
): Promise<CodexUsageResetResponse> {
  const res = await api.post(
    `/api/channel/${channelId}/codex/usage/reset`,
    {},
    channelActionConfig({ disableDuplicate: true })
  )
  return res.data
}

export async function getMiniMaxTokenPlanUsage(
  channelId: number,
  keyIndex = 0
): Promise<ChannelPlanUsageResponse> {
  const config: ApiRequestConfig = {
    skipBusinessError: true,
    disableDuplicate: true,
  }
  const res = await api.get(`/api/channel/${channelId}/minimax/usage`, {
    ...config,
    params: { key_index: Math.max(Math.floor(keyIndex), 0) } as Record<
      string,
      number
    >,
  })
  return res.data
}

export async function getZhipuCodingPlanUsage(
  channelId: number,
  keyIndex = 0
): Promise<ChannelPlanUsageResponse> {
  const config: ApiRequestConfig = {
    skipBusinessError: true,
    disableDuplicate: true,
  }
  const res = await api.get(
    `/api/channel/${channelId}/zhipu/coding_plan/usage`,
    {
      ...config,
      params: { key_index: Math.max(Math.floor(keyIndex), 0) } as Record<
        string,
        number
      >,
    }
  )
  return res.data
}

export type ZcodeStartPlanAuthProvider = 'zai' | 'bigmodel'

export type ZcodeStartPlanAuthInitResponse = {
  success: boolean
  message?: string
  data?: {
    channel_id?: number
    provider?: ZcodeStartPlanAuthProvider
    authorize_url?: string
    expires_at?: number
    poll_interval_sec?: number
  }
}

export type ZcodeStartPlanAuthPollResponse = {
  success: boolean
  message?: string
  data?: {
    status?: 'pending' | 'failed' | 'ready' | 'expired'
    provider?: ZcodeStartPlanAuthProvider
    user_id?: string
    user_name?: string
    email?: string
    jwt_expires_at?: number
  }
}

/**
 * Start ZCode StartPlan device-style OAuth flow (replicates ZCode CLI
 * /api/v1/oauth/cli/init). Returns authorize_url for the admin to open.
 */
export async function initZcodeStartPlanAuth(
  channelId: number,
  provider: ZcodeStartPlanAuthProvider = 'zai'
): Promise<ZcodeStartPlanAuthInitResponse> {
  const res = await api.post(
    `/api/channel/${channelId}/zcode/start_plan/auth/init`,
    { provider },
    { skipBusinessError: true, disableDuplicate: true }
  )
  return res.data
}

/**
 * Poll the StartPlan OAuth flow; backend writes the JWT back to the
 * channel key when status becomes ready.
 */
export async function pollZcodeStartPlanAuth(
  channelId: number
): Promise<ZcodeStartPlanAuthPollResponse> {
  const res = await api.get(
    `/api/channel/${channelId}/zcode/start_plan/auth/poll`,
    { skipBusinessError: true, disableDuplicate: true }
  )
  return res.data
}

export async function getKimiCodingPlanUsage(
  channelId: number,
  keyIndex = 0
): Promise<ChannelPlanUsageResponse> {
  const config: ApiRequestConfig = {
    skipBusinessError: true,
    disableDuplicate: true,
  }
  const res = await api.get(
    `/api/channel/${channelId}/kimi/coding_plan/usage`,
    {
      ...config,
      params: { key_index: Math.max(Math.floor(keyIndex), 0) } as Record<
        string,
        number
      >,
    }
  )
  return res.data
}

export async function getQwenTokenPlanUsage(
  channelId: number,
  keyIndex = 0
): Promise<ChannelPlanUsageResponse> {
  const config: ApiRequestConfig = {
    skipBusinessError: true,
    disableDuplicate: true,
  }
  const res = await api.get(`/api/channel/${channelId}/qwen/token_plan/usage`, {
    ...config,
    params: { key_index: Math.max(Math.floor(keyIndex), 0) } as Record<
      string,
      number
    >,
  })
  return res.data
}

// ============================================================================
// MiniMax Code（OAuth 设备码登录渠道）
// ============================================================================

export type MiniMaxCodeRegion = 'cn' | 'global'

export type MiniMaxCodeAuthStartResponse = {
  success: boolean
  message?: string
  data?: {
    region?: MiniMaxCodeRegion
    user_code?: string
    verification_url?: string
    verification_url_complete?: string
    interval_ms?: number
    expires_in?: number
  }
}

export type MiniMaxCodeAuthPollResponse = {
  success: boolean
  message?: string
  data?: {
    status?: 'pending' | 'ready' | 'denied' | 'expired'
    interval_ms?: number
    region?: MiniMaxCodeRegion
    user_code?: string
    expires_at?: string
    group_id?: string
    channel_id?: number
    key?: string
  }
}

export type MiniMaxCodeUsageSection = {
  success: boolean
  message?: string
  data?: unknown
}

export type MiniMaxCodeUsageResponse = {
  success: boolean
  message?: string
  data?: {
    account?: {
      region?: string
      user_name?: string
      email?: string
      group_id?: string
      expires_at?: string
    }
    summary?: {
      credit_balance?: string | null
      credit_fallback_enabled?: boolean | null
      credit_details?: Record<string, unknown>[]
      reset_cards?: Record<string, unknown>[]
      signin_days?: Record<string, unknown>[]
    }
    remains?: MiniMaxCodeUsageSection
    credit?: MiniMaxCodeUsageSection
    reset_cards?: MiniMaxCodeUsageSection
    signin?: MiniMaxCodeUsageSection
    credit_details?: MiniMaxCodeUsageSection
  }
}

export async function startMiniMaxCodeAuth(
  region: MiniMaxCodeRegion = 'cn',
  channelId?: number
): Promise<MiniMaxCodeAuthStartResponse> {
  const path = channelId
    ? `/api/channel/${channelId}/minimaxcode/oauth/start`
    : '/api/channel/minimaxcode/oauth/start'
  const res = await api.post(
    path,
    { region },
    {
      skipBusinessError: true,
      disableDuplicate: true,
    }
  )
  return res.data
}

export async function pollMiniMaxCodeAuth(
  channelId?: number
): Promise<MiniMaxCodeAuthPollResponse> {
  const path = channelId
    ? `/api/channel/${channelId}/minimaxcode/oauth/poll`
    : '/api/channel/minimaxcode/oauth/poll'
  const res = await api.post(
    path,
    {},
    {
      skipBusinessError: true,
      disableDuplicate: true,
    }
  )
  return res.data
}

export async function getMiniMaxCodeUsage(
  channelId: number
): Promise<MiniMaxCodeUsageResponse> {
  const res = await api.get(`/api/channel/${channelId}/minimaxcode/usage`, {
    skipBusinessError: true,
    disableDuplicate: true,
  })
  return res.data
}

export async function refreshMiniMaxCodeCredential(channelId: number): Promise<{
  success: boolean
  message?: string
  data?: { expires_at?: string; last_refresh?: string; group_id?: string }
}> {
  const res = await api.post(
    `/api/channel/${channelId}/minimaxcode/refresh`,
    {},
    { skipBusinessError: true, disableDuplicate: true }
  )
  return res.data
}

export async function consumeMiniMaxCodeResetCard(
  channelId: number,
  // 原样回传卡片列表里的值，上游类型未固定（数字或字符串）
  sourceType: unknown,
  outBizNo: string
): Promise<{ success: boolean; message?: string; data?: unknown }> {
  const res = await api.post(
    `/api/channel/${channelId}/minimaxcode/reset_card/use`,
    { source_type: sourceType, out_biz_no: outBizNo },
    { skipBusinessError: true, disableDuplicate: true }
  )
  return res.data
}

export async function updateMiniMaxCodeCreditFallback(
  channelId: number,
  enabled: boolean
): Promise<{ success: boolean; message?: string; data?: unknown }> {
  const res = await api.post(
    `/api/channel/${channelId}/minimaxcode/credit_fallback`,
    { enabled },
    { skipBusinessError: true, disableDuplicate: true }
  )
  return res.data
}

export async function claimMiniMaxCodeSignin(
  channelId: number
): Promise<{ success: boolean; message?: string; data?: unknown }> {
  const res = await api.post(
    `/api/channel/${channelId}/minimaxcode/signin/claim`,
    {},
    { skipBusinessError: true, disableDuplicate: true }
  )
  return res.data
}

// ============================================================================
// Kimi Code（OAuth 设备码登录渠道）
// ============================================================================

export type { KimiCodeRegion } from './lib/kimicode'

export type KimiCodeAuthStartResponse = {
  success: boolean
  message?: string
  data?: {
    region?: KimiCodeRegion
    user_code?: string
    verification_url?: string
    verification_url_complete?: string
    interval_ms?: number
    expires_in?: number
  }
}

export type KimiCodeAuthPollResponse = {
  success: boolean
  message?: string
  data?: {
    status?: 'pending' | 'ready' | 'denied' | 'expired'
    interval_ms?: number
    region?: KimiCodeRegion
    user_code?: string
    expires_at?: number
    base_url?: string
    channel_id?: number
    key?: string
  }
}

export type KimiCodeCredentialRefreshResponse = {
  success: boolean
  message?: string
  data?: {
    channel_id?: number
    expires_at?: number
    last_refresh?: string
    auth_required?: boolean
  }
}

export async function startKimiCodeAuth(
  region: KimiCodeRegion = 'cn',
  channelId?: number
): Promise<KimiCodeAuthStartResponse> {
  const hasChannelId =
    typeof channelId === 'number' && Number.isFinite(channelId) && channelId > 0
  const path = hasChannelId
    ? `/api/channel/${channelId}/kimicode/oauth/start`
    : '/api/channel/kimicode/oauth/start'
  const res = await api.post(
    path,
    { region },
    { skipBusinessError: true, disableDuplicate: true }
  )
  return res.data
}

export async function pollKimiCodeAuth(
  channelId?: number
): Promise<KimiCodeAuthPollResponse> {
  const hasChannelId =
    typeof channelId === 'number' && Number.isFinite(channelId) && channelId > 0
  const path = hasChannelId
    ? `/api/channel/${channelId}/kimicode/oauth/poll`
    : '/api/channel/kimicode/oauth/poll'
  const res = await api.post(
    path,
    {},
    { skipBusinessError: true, disableDuplicate: true }
  )
  return res.data
}

export async function refreshKimiCodeCredential(
  channelId: number
): Promise<KimiCodeCredentialRefreshResponse> {
  const res = await api.post(
    `/api/channel/${channelId}/kimicode/refresh`,
    {},
    { skipBusinessError: true, disableDuplicate: true }
  )
  return res.data
}

// ============================================================================
// Multi-Key Management
// ============================================================================

/**
 * Manage multi-key channel operations
 */
export async function manageMultiKeys(
  params: MultiKeyManageParams
): Promise<MultiKeyStatusResponse | { success: boolean; message?: string }> {
  const res = await api.post(
    '/api/channel/multi_key/manage',
    params,
    channelActionConfig()
  )
  return res.data
}

/**
 * Get key status for multi-key channel
 */
export async function getMultiKeyStatus(
  channelId: number,
  page = 1,
  pageSize = 50,
  status?: number
): Promise<MultiKeyStatusResponse> {
  return manageMultiKeys({
    channel_id: channelId,
    action: 'get_key_status',
    page,
    page_size: pageSize,
    status,
  }) as Promise<MultiKeyStatusResponse>
}

/**
 * Enable a specific key in multi-key channel
 */
export async function enableMultiKey(
  channelId: number,
  keyIndex: number
): Promise<{ success: boolean; message?: string }> {
  return manageMultiKeys({
    channel_id: channelId,
    action: 'enable_key',
    key_index: keyIndex,
  }) as Promise<{ success: boolean; message?: string }>
}

/**
 * Disable a specific key in multi-key channel
 */
export async function disableMultiKey(
  channelId: number,
  keyIndex: number
): Promise<{ success: boolean; message?: string }> {
  return manageMultiKeys({
    channel_id: channelId,
    action: 'disable_key',
    key_index: keyIndex,
  }) as Promise<{ success: boolean; message?: string }>
}

/**
 * Delete a specific key in multi-key channel
 */
export async function deleteMultiKey(
  channelId: number,
  keyIndex: number
): Promise<{ success: boolean; message?: string }> {
  return manageMultiKeys({
    channel_id: channelId,
    action: 'delete_key',
    key_index: keyIndex,
  }) as Promise<{ success: boolean; message?: string }>
}

/**
 * Enable all keys in multi-key channel
 */
export async function enableAllMultiKeys(
  channelId: number
): Promise<{ success: boolean; message?: string }> {
  return manageMultiKeys({
    channel_id: channelId,
    action: 'enable_all_keys',
  }) as Promise<{ success: boolean; message?: string }>
}

/**
 * Disable all keys in multi-key channel
 */
export async function disableAllMultiKeys(
  channelId: number
): Promise<{ success: boolean; message?: string }> {
  return manageMultiKeys({
    channel_id: channelId,
    action: 'disable_all_keys',
  }) as Promise<{ success: boolean; message?: string }>
}

/**
 * Delete all disabled keys in multi-key channel
 */
export async function deleteDisabledMultiKeys(
  channelId: number
): Promise<{ success: boolean; message?: string; data?: number }> {
  return manageMultiKeys({
    channel_id: channelId,
    action: 'delete_disabled_keys',
  }) as Promise<{ success: boolean; message?: string; data?: number }>
}

// ============================================================================
// Tag Operations
// ============================================================================

/**
 * Enable all channels with a specific tag
 */
export async function enableTagChannels(
  tag: string
): Promise<{ success: boolean; message?: string }> {
  const res = await api.post(
    '/api/channel/tag/enabled',
    { tag },
    channelActionConfig()
  )
  return res.data
}

/**
 * Disable all channels with a specific tag
 */
export async function disableTagChannels(
  tag: string
): Promise<{ success: boolean; message?: string }> {
  const res = await api.post(
    '/api/channel/tag/disabled',
    { tag },
    channelActionConfig()
  )
  return res.data
}

/**
 * Edit all channels with a specific tag
 */
export async function editTagChannels(
  params: TagOperationParams
): Promise<{ success: boolean; message?: string }> {
  const res = await api.put('/api/channel/tag', params, channelActionConfig())
  return res.data
}

/**
 * Get models for a specific tag
 */
export async function getTagModels(
  tag: string
): Promise<{ success: boolean; message?: string; data?: string }> {
  const res = await api.get('/api/channel/tag/models', { params: { tag } })
  return res.data
}

// ============================================================================
// Utility Functions
// ============================================================================

/**
 * Fetch models from a custom endpoint (for testing before creating channel)
 */
export async function fetchModels(data: {
  base_url: string
  type: number
  key: string
  other?: string
}): Promise<FetchModelsResponse> {
  const res = await api.post(
    '/api/channel/fetch_models',
    data,
    channelActionConfig()
  )
  return res.data
}

/**
 * Delete an Ollama model from a channel
 */
export async function deleteOllamaModel(params: {
  channel_id: number
  model_name: string
}): Promise<{ success: boolean; message?: string }> {
  const res = await api.delete(
    '/api/channel/ollama/delete',
    channelActionConfig({ data: params })
  )
  return res.data
}

/**
 * Test all enabled channels
 */
export async function testAllChannels(): Promise<{
  success: boolean
  message?: string
}> {
  const res = await api.get('/api/channel/test', channelActionConfig())
  return res.data
}

/**
 * Update balance for all enabled channels
 */
export async function updateAllChannelsBalance(): Promise<{
  success: boolean
  message?: string
}> {
  const res = await api.get(
    '/api/channel/update_balance',
    channelActionConfig()
  )
  return res.data
}

/**
 * Get all available models
 */
export async function getAllModels(): Promise<{
  success: boolean
  message?: string
  data?: Array<{ id: string; [key: string]: unknown }>
}> {
  const res = await api.get('/api/channel/models')
  return res.data
}

/**
 * Get all enabled models
 */
export async function getEnabledModels(): Promise<{
  success: boolean
  message?: string
  data?: string[]
}> {
  const res = await api.get('/api/channel/models_enabled')
  return res.data
}

// ============================================================================
// Ollama Utilities
// ============================================================================

/**
 * Check Ollama version for a given channel
 */
export async function getOllamaVersion(
  channelId: number
): Promise<{ success: boolean; message?: string; data?: { version: string } }> {
  const res = await api.get(`/api/channel/ollama/version/${channelId}`)
  return res.data
}

// ============================================================================
// Group Management
// ============================================================================

/**
 * Get all available groups (re-exported from users API for convenience)
 */
export const getGroups = getUserGroups

// ============================================================================
// Prefill Groups (Model Groups)
// ============================================================================

/**
 * Get prefill groups for quick model selection
 */
export async function getPrefillGroups(
  type: 'model' | 'group' = 'model'
): Promise<{
  success: boolean
  message?: string
  data?: Array<{ id: number; name: string; items: string | string[] }>
}> {
  const res = await api.get('/api/prefill_group', { params: { type } })
  return res.data
}
