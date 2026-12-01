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
export type AuthFailureVariant = 'disabled' | 'failed'

export type AuthFailurePayload = {
  variant: AuthFailureVariant
  code?: string
  title?: string
  message: string
  reason?: string
  method?: string
  mode?: 'login' | 'bind'
  userId?: number | string
  username?: string
  disabledUntil?: number
  timestamp?: number
}

export const AUTH_FAILURE_STORAGE_KEY = 'newapi:auth-failure'
export const AUTH_FAILURE_EVENT = 'newapi:auth-failure-navigate'

const BLOCKING_LOGIN_ERROR_CODES = new Set([
  'user_disabled',
  'browser_env_invalid',
  'oauth_email_repair_required',
  'password_login_disabled',
  'oauth_register_disabled',
  'oauth_not_enabled',
  'oauth_state_invalid',
  'oauth_access_denied',
  'oauth_authorization_failed',
  'oauth_user_deleted',
  'oauth_github_account_too_young',
  'oauth_trust_level_low',
  'oauth_email_already_bound',
  'oauth_ownership_transfer_unavailable',
  'oauth_already_bound',
  'ip_banned',
])

type RawErrorResponse = {
  success?: unknown
  code?: unknown
  message?: unknown
  data?: {
    error_type?: unknown
    disable_reason?: unknown
    user_id?: unknown
    username?: unknown
    disabled_until?: unknown
  }
}

type AxiosLikeError = {
  message?: unknown
  response?: {
    status?: number
    data?: unknown
  }
}

let lastDispatchedKey = ''
let lastDispatchedAt = 0

function unwrapErrorData(input: unknown): {
  status?: number
  rawData: unknown
  fallbackMessage: string
} {
  if (input && typeof input === 'object' && 'response' in input) {
    const err = input as AxiosLikeError
    return {
      status: err.response?.status,
      rawData: err.response?.data,
      fallbackMessage: typeof err.message === 'string' ? err.message : '',
    }
  }
  return {
    rawData: input,
    fallbackMessage: input instanceof Error ? input.message : '',
  }
}

export function extractAccountDisabledPayload(
  input: unknown,
  extras?: { method?: string; mode?: 'login' | 'bind' }
): AuthFailurePayload | null {
  const { rawData } = unwrapErrorData(input)
  if (!rawData || typeof rawData !== 'object') return null

  const body = rawData as RawErrorResponse
  const isDisabled =
    body.data?.error_type === 'user_disabled' || body.code === 'user_disabled'
  if (!isDisabled) return null

  const message = typeof body.message === 'string' ? body.message.trim() : ''
  const reason =
    typeof body.data?.disable_reason === 'string'
      ? body.data.disable_reason.trim()
      : ''
  const rawUserId = body.data?.user_id
  const userId =
    typeof rawUserId === 'number' || typeof rawUserId === 'string'
      ? rawUserId
      : undefined
  const username =
    typeof body.data?.username === 'string' ? body.data.username.trim() : ''
  const rawUntil = body.data?.disabled_until
  const disabledUntil =
    typeof rawUntil === 'number' && Number.isFinite(rawUntil)
      ? rawUntil
      : undefined

  return {
    variant: 'disabled',
    code: 'user_disabled',
    message,
    reason,
    userId,
    username,
    disabledUntil,
    method: extras?.method,
    mode: extras?.mode,
  }
}

export function extractErrorMessage(input: unknown, fallback = ''): string {
  const { rawData, fallbackMessage } = unwrapErrorData(input)
  if (typeof rawData === 'string' && rawData.trim()) {
    return rawData.trim()
  }
  if (rawData && typeof rawData === 'object') {
    const body = rawData as RawErrorResponse
    if (typeof body.message === 'string' && body.message.trim()) {
      return body.message.trim()
    }
  }
  if (fallbackMessage.trim()) {
    return fallbackMessage.trim()
  }
  return fallback
}

export function extractBlockingAuthFailure(
  input: unknown,
  extras?: {
    method?: string
    mode?: 'login' | 'bind'
    forcePage?: boolean
    fallbackMessage?: string
  }
): AuthFailurePayload | null {
  const disabled = extractAccountDisabledPayload(input, extras)
  if (disabled) return disabled

  const { status, rawData } = unwrapErrorData(input)
  if (status === 403 && typeof rawData === 'string' && rawData.trim()) {
    return {
      variant: 'failed',
      code: 'ip_banned',
      message: rawData.trim(),
      method: extras?.method,
      mode: extras?.mode,
    }
  }

  let code: string | undefined
  if (rawData && typeof rawData === 'object') {
    const body = rawData as RawErrorResponse
    if (typeof body.code === 'string' && body.code.trim()) {
      code = body.code.trim()
    }
  }

  const message = extractErrorMessage(input, extras?.fallbackMessage ?? '')
  if (code && BLOCKING_LOGIN_ERROR_CODES.has(code)) {
    return {
      variant: 'failed',
      code,
      message,
      method: extras?.method,
      mode: extras?.mode,
    }
  }

  if (extras?.forcePage) {
    return {
      variant: 'failed',
      code,
      message,
      method: extras?.method,
      mode: extras?.mode,
    }
  }

  return null
}

export function saveAuthFailure(
  payload: AuthFailurePayload
): AuthFailurePayload {
  const stored: AuthFailurePayload = {
    ...payload,
    timestamp: payload.timestamp ?? Date.now(),
  }
  if (typeof window !== 'undefined') {
    try {
      window.sessionStorage.setItem(
        AUTH_FAILURE_STORAGE_KEY,
        JSON.stringify(stored)
      )
    } catch {
      /* empty */
    }
  }
  return stored
}

export function readAuthFailure(): AuthFailurePayload | null {
  if (typeof window === 'undefined') return null
  try {
    const raw = window.sessionStorage.getItem(AUTH_FAILURE_STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as AuthFailurePayload
    if (!parsed || typeof parsed !== 'object') return null
    return parsed
  } catch {
    return null
  }
}

export function clearAuthFailure(): void {
  if (typeof window === 'undefined') return
  try {
    window.sessionStorage.removeItem(AUTH_FAILURE_STORAGE_KEY)
  } catch {
    /* empty */
  }
}

export function openAuthFailurePage(payload: AuthFailurePayload): void {
  if (typeof window === 'undefined') return

  const key = [
    payload.variant,
    payload.code ?? '',
    payload.message ?? '',
    payload.reason ?? '',
    payload.userId ?? '',
    payload.disabledUntil ?? '',
  ].join('\n')
  const now = Date.now()
  if (key === lastDispatchedKey && now - lastDispatchedAt < 500) {
    return
  }
  lastDispatchedKey = key
  lastDispatchedAt = now

  const stored = saveAuthFailure(payload)
  const event = new CustomEvent<AuthFailurePayload>(AUTH_FAILURE_EVENT, {
    detail: stored,
    cancelable: true,
  })
  const handled = !window.dispatchEvent(event)
  if (!handled && window.location.pathname !== '/auth-failed') {
    window.location.replace('/auth-failed')
  }
}
