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

import type {
  ApiResponse,
  UserProfile,
  UpdateUserRequest,
  UpdateUserSettingsRequest,
  DeleteAccountRequest,
  CheckinStatusResponse,
  CheckinResponse,
  UserSessionItem,
} from './types'

// ============================================================================
// User Profile APIs
// ============================================================================

/**
 * Get current user profile
 */
export async function getUserProfile(): Promise<ApiResponse<UserProfile>> {
  const res = await api.get('/api/user/self')
  return res.data
}

/**
 * Set or change the login password (dedicated endpoint, session-only)
 */
export async function updateSelfPassword(data: {
  password: string
  original_password?: string
}): Promise<ApiResponse<{ has_password: boolean }>> {
  const res = await api.put('/api/user/self/password', data)
  return res.data
}

/**
 * Update user profile
 */
export async function updateUserProfile(
  data: UpdateUserRequest,
  turnstileToken?: string
): Promise<ApiResponse> {
  const params = turnstileToken ? { turnstile: turnstileToken } : undefined
  const res = await api.put('/api/user/self', data, { params })
  return res.data
}

/**
 * Update user settings
 */
export async function updateUserSettings(
  data: UpdateUserSettingsRequest
): Promise<ApiResponse> {
  const res = await api.put('/api/user/setting', data)
  return res.data
}

/**
 * Update interface language preference
 */
export async function updateUserLanguage(
  language: string
): Promise<ApiResponse> {
  const res = await api.put('/api/user/self', { language })
  return res.data
}

/**
 * Delete user account
 */
export async function deleteUserAccount(
  data?: DeleteAccountRequest
): Promise<ApiResponse> {
  const res = await api.delete('/api/user/self', { data })
  return res.data
}

/**
 * Generate/regenerate system access token
 */
export async function generateAccessToken(): Promise<ApiResponse<string>> {
  const res = await api.post('/api/user/token')
  return res.data
}

/**
 * Revoke current system access token
 */
export async function revokeAccessToken(): Promise<ApiResponse> {
  const res = await api.delete('/api/user/token')
  return res.data
}

/**
 * List current user's browser sessions
 */
export async function getSelfSessions(
  includeRevoked = false
): Promise<ApiResponse<UserSessionItem[]>> {
  const res = await api.get('/api/user/sessions', {
    params: includeRevoked ? { include_revoked: 'true' } : undefined,
  })
  return res.data
}

/**
 * Revoke one of the current user's sessions
 */
export async function revokeSelfSession(
  sessionId: string
): Promise<ApiResponse<{ revoked: boolean }>> {
  const res = await api.delete(
    `/api/user/sessions/${encodeURIComponent(sessionId)}`
  )
  return res.data
}

/**
 * Revoke all other active sessions for the current user
 */
export async function revokeOtherSelfSessions(): Promise<
  ApiResponse<{ revoked_count: number }>
> {
  const res = await api.post('/api/user/sessions/revoke_others')
  return res.data
}

// ============================================================================
// Account Binding APIs
// ============================================================================

/**
 * Send email verification code
 */
export async function sendEmailVerification(
  email: string,
  turnstileToken?: string
): Promise<ApiResponse> {
  const params = new URLSearchParams({ email, purpose: 'bind' })
  if (turnstileToken) {
    params.append('turnstile', turnstileToken)
  }
  const res = await api.get(`/api/verification?${params}`, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

/**
 * Bind email account
 */
export async function bindEmail(
  email: string,
  code: string
): Promise<ApiResponse> {
  const res = await api.post('/api/oauth/email/bind', {
    email,
    code,
  })
  return res.data
}

/**
 * Bind WeChat account
 */
export async function bindWeChat(code: string): Promise<ApiResponse> {
  const res = await api.get(`/api/oauth/wechat/bind?code=${code}`)
  return res.data
}

// ============================================================================
// Custom OAuth Binding APIs
// ============================================================================

export interface CustomOAuthBinding {
  provider_id: string | number
  provider_name: string
  provider_slug?: string
  provider_icon?: string
  provider_user_id?: string
  external_id?: string
}

/**
 * Get current user's custom OAuth bindings
 */
export async function getSelfOAuthBindings(): Promise<
  ApiResponse<CustomOAuthBinding[]>
> {
  const res = await api.get('/api/user/oauth/bindings')
  return res.data
}

/**
 * Unbind a custom OAuth provider for current user
 */
export async function unbindCustomOAuth(
  providerId: string
): Promise<ApiResponse> {
  const res = await api.delete(`/api/user/oauth/bindings/${providerId}`)
  return res.data
}

// ============================================================================
// Checkin APIs
// ============================================================================

/**
 * Get checkin status for a specific month
 */
export async function getCheckinStatus(
  month: string
): Promise<ApiResponse<CheckinStatusResponse>> {
  const res = await api.get(`/api/user/checkin?month=${month}`)
  return res.data
}

/**
 * Perform daily checkin
 */
export async function performCheckin(
  turnstileToken?: string
): Promise<ApiResponse<CheckinResponse>> {
  const url = turnstileToken
    ? `/api/user/checkin?turnstile=${encodeURIComponent(turnstileToken)}`
    : '/api/user/checkin'
  const res = await api.post(url)
  return res.data
}

/**
 * Perform makeup check-in for a missed date (YYYY-MM-DD)
 */
export async function makeupCheckin(
  date: string,
  turnstileToken?: string
): Promise<ApiResponse<CheckinResponse>> {
  const url = turnstileToken
    ? `/api/user/checkin/makeup?turnstile=${encodeURIComponent(turnstileToken)}`
    : '/api/user/checkin/makeup'
  const res = await api.post(url, { date })
  return res.data
}
