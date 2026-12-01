/*
Copyright (C) 2025 QuantumNous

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

export const AUTH_FAILURE_STORAGE_KEY = 'newapi:auth-failure';
export const AUTH_FAILURE_EVENT = 'newapi:auth-failure-navigate';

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
]);

let lastDispatchedKey = '';
let lastDispatchedMessage = '';
let lastDispatchedAt = 0;

function unwrapErrorData(input) {
  if (input && typeof input === 'object' && 'response' in input) {
    return {
      status: input.response?.status,
      rawData: input.response?.data,
      fallbackMessage: typeof input.message === 'string' ? input.message : '',
    };
  }
  return {
    rawData: input,
    fallbackMessage: input instanceof Error ? input.message : '',
  };
}

export function extractAccountDisabledPayload(input, extras = {}) {
  const { rawData } = unwrapErrorData(input);
  if (!rawData || typeof rawData !== 'object') {
    return null;
  }

  const businessData =
    rawData.data && typeof rawData.data === 'object' ? rawData.data : rawData;
  const isDisabled =
    businessData.error_type === 'user_disabled' ||
    rawData.code === 'user_disabled';
  if (!isDisabled) {
    return null;
  }

  return {
    variant: 'disabled',
    code: 'user_disabled',
    message: typeof rawData.message === 'string' ? rawData.message.trim() : '',
    reason:
      typeof businessData.disable_reason === 'string'
        ? businessData.disable_reason.trim()
        : '',
    userId:
      typeof businessData.user_id === 'number' ||
      typeof businessData.user_id === 'string'
        ? businessData.user_id
        : undefined,
    username:
      typeof businessData.username === 'string'
        ? businessData.username.trim()
        : '',
    disabledUntil:
      typeof businessData.disabled_until === 'number' &&
      Number.isFinite(businessData.disabled_until)
        ? businessData.disabled_until
        : undefined,
    method: extras.method,
    mode: extras.mode,
  };
}

export function extractAuthErrorMessage(input, fallback = '') {
  const { rawData, fallbackMessage } = unwrapErrorData(input);
  if (typeof rawData === 'string' && rawData.trim()) {
    return rawData.trim();
  }
  if (rawData && typeof rawData === 'object') {
    if (typeof rawData.message === 'string' && rawData.message.trim()) {
      return rawData.message.trim();
    }
  }
  if (fallbackMessage.trim()) {
    return fallbackMessage.trim();
  }
  return fallback;
}

export function extractBlockingAuthFailure(input, extras = {}) {
  const disabled = extractAccountDisabledPayload(input, extras);
  if (disabled) {
    return disabled;
  }

  const { status, rawData } = unwrapErrorData(input);
  if (status === 403 && typeof rawData === 'string' && rawData.trim()) {
    return {
      variant: 'failed',
      code: 'ip_banned',
      message: rawData.trim(),
      method: extras.method,
      mode: extras.mode,
    };
  }

  const code =
    rawData && typeof rawData === 'object' && typeof rawData.code === 'string'
      ? rawData.code.trim()
      : '';
  const message = extractAuthErrorMessage(input, extras.fallbackMessage || '');

  if (code && BLOCKING_LOGIN_ERROR_CODES.has(code)) {
    return {
      variant: 'failed',
      code,
      message,
      method: extras.method,
      mode: extras.mode,
    };
  }

  if (extras.forcePage) {
    return {
      variant: 'failed',
      code: code || undefined,
      message,
      method: extras.method,
      mode: extras.mode,
    };
  }

  return null;
}

export function saveAuthFailure(payload) {
  const stored = {
    ...payload,
    timestamp: payload?.timestamp ?? Date.now(),
  };
  if (typeof window !== 'undefined') {
    try {
      window.sessionStorage.setItem(
        AUTH_FAILURE_STORAGE_KEY,
        JSON.stringify(stored),
      );
    } catch {
      // ignore storage errors
    }
  }
  return stored;
}

export function readAuthFailure() {
  if (typeof window === 'undefined') {
    return null;
  }
  try {
    const raw = window.sessionStorage.getItem(AUTH_FAILURE_STORAGE_KEY);
    if (!raw) {
      return null;
    }
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === 'object' ? parsed : null;
  } catch {
    return null;
  }
}

export function clearAuthFailure() {
  if (typeof window === 'undefined') {
    return;
  }
  try {
    window.sessionStorage.removeItem(AUTH_FAILURE_STORAGE_KEY);
  } catch {
    // ignore storage errors
  }
}

export function isRecentAuthFailureMessage(message) {
  return (
    typeof message === 'string' &&
    message !== '' &&
    message === lastDispatchedMessage &&
    Date.now() - lastDispatchedAt < 1500
  );
}

export function openAuthFailurePage(payload) {
  if (typeof window === 'undefined') {
    return;
  }

  const key = [
    payload?.variant || '',
    payload?.code || '',
    payload?.message || '',
    payload?.reason || '',
    payload?.userId || '',
    payload?.disabledUntil || '',
  ].join('\n');
  const now = Date.now();
  if (key === lastDispatchedKey && now - lastDispatchedAt < 500) {
    return;
  }

  lastDispatchedKey = key;
  lastDispatchedMessage = payload?.message || '';
  lastDispatchedAt = now;

  const stored = saveAuthFailure(payload);
  const event = new CustomEvent(AUTH_FAILURE_EVENT, {
    detail: stored,
    cancelable: true,
  });
  const handled = !window.dispatchEvent(event);
  if (!handled && window.location.pathname !== '/login-failed') {
    window.location.replace('/login-failed');
  }
}
