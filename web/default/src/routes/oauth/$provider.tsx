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
import {
  createFileRoute,
  useNavigate,
  useParams,
  useSearch,
} from '@tanstack/react-router'
import type { AxiosRequestConfig } from 'axios'
import i18next from 'i18next'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

import {
  confirmOAuthOwnershipTransfer,
  getOAuthOwnershipTransferStatus,
  sendOAuthOwnershipTransferCode,
  type OAuthOwnershipTransferView,
} from '@/features/auth/api'
import { OAuthCallbackScreen } from '@/features/auth/components/oauth-callback-screen'
import { OAUTH_BIND_STORAGE_KEY } from '@/features/auth/constants'
import { api, getSelf } from '@/lib/api'
import {
  clearAuthFailure,
  extractBlockingAuthFailure,
  openAuthFailurePage,
} from '@/lib/auth-failure'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'

type OAuthRequestConfig = AxiosRequestConfig & {
  skipBusinessError?: boolean
  skipErrorHandler?: boolean
}

function OAuthCallback() {
  const navigate = useNavigate()
  const { provider } = useParams({ from: '/oauth/$provider' }) as {
    provider: string
  }
  const search = useSearch({ from: '/oauth/$provider' }) as {
    code?: string
    state?: string
    error?: string
    error_description?: string
    redirect?: string
  }
  const [mode, setMode] = useState<'login' | 'bind'>(() => {
    if (typeof window === 'undefined') return 'login'
    return window.opener ? 'bind' : 'login'
  })
  const [ownershipTransfer, setOwnershipTransfer] =
    useState<OAuthOwnershipTransferView | null>(null)
  const [ownershipError, setOwnershipError] = useState('')
  const [isSendingCode, setIsSendingCode] = useState(false)
  const [isConfirming, setIsConfirming] = useState(false)
  const hasExecuted = useRef(false)

  useEffect(() => {
    if (typeof window === 'undefined') return
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setMode(window.opener ? 'bind' : 'login')
  }, [])

  useEffect(() => {
    if (hasExecuted.current) return
    hasExecuted.current = true
    ;(async () => {
      const safeNavigate = (target: string) => {
        navigate({ to: target as never, replace: true })
        if (typeof window !== 'undefined') {
          setTimeout(() => {
            const normalizedTarget = target.startsWith('/')
              ? target
              : `/${target}`
            const currentPath =
              window.location.pathname + window.location.search
            if (
              currentPath !== normalizedTarget &&
              currentPath !== `${normalizedTarget}/`
            ) {
              window.location.replace(target)
            }
          }, 100)
        }
      }

      const isSteam = provider?.toLowerCase() === 'steam'
      const isBindingFlow =
        typeof window !== 'undefined' ? Boolean(window.opener) : mode === 'bind'
      if (isBindingFlow && mode !== 'bind') {
        setMode('bind')
      } else if (!isBindingFlow && mode !== 'login') {
        setMode('login')
      }
      const currentMode: 'login' | 'bind' = isBindingFlow ? 'bind' : 'login'
      // 授权被拒绝等错误回调没有 code，转发给后端生成友好提示
      if (!isSteam && !search?.code && !search?.error) {
        openAuthFailurePage({
          variant: 'failed',
          code: 'oauth_authorization_failed',
          message: i18next.t('Missing code'),
          method: provider,
          mode: currentMode,
        })
        return
      }
      const notifyBindingResult = (status: 'success' | 'error') => {
        if (typeof window === 'undefined') return
        try {
          window.localStorage.setItem(
            OAUTH_BIND_STORAGE_KEY,
            JSON.stringify({
              provider,
              status,
              timestamp: Date.now(),
            })
          )
        } catch (_error) {
          // ignore storage write failures
          void _error
        }
      }

      const closeBindingWindow = () => {
        if (typeof window === 'undefined') return
        window.close()
        setTimeout(() => {
          if (!window.closed) {
            window.location.replace('/_authenticated/profile/')
          }
        }, 200)
      }

      const finalizeLogin = async (): Promise<boolean> => {
        try {
          const selfResponse = (await getSelf()) as {
            success?: boolean
            data?: AuthUser | null
          }
          if (selfResponse?.success && selfResponse.data) {
            useAuthStore.getState().auth.setUser(selfResponse.data)
            try {
              if (
                typeof window !== 'undefined' &&
                selfResponse.data?.id != null
              ) {
                window.localStorage.setItem('uid', String(selfResponse.data.id))
              }
            } catch (_error) {
              void _error
            }
            return true
          }
        } catch (_error) {
          void _error
        }
        return false
      }

      const redirectAfterLogin = (target?: string) => {
        clearAuthFailure()
        const to = target || search?.redirect || '/dashboard'
        safeNavigate(to)
        toast.success(i18next.t('Signed in successfully!'))
      }

      const handleBindingFailure = (source: unknown) => {
        notifyBindingResult('error')
        const failure = extractBlockingAuthFailure(source, {
          method: provider,
          mode: 'bind',
          forcePage: true,
          fallbackMessage: i18next.t('OAuth failed'),
        })
        if (failure) {
          openAuthFailurePage(failure)
        }
      }

      const handleLoginFailure = async (source: unknown) => {
        const failure = extractBlockingAuthFailure(source, {
          method: provider,
          mode: 'login',
          forcePage: true,
          fallbackMessage: i18next.t('OAuth failed'),
        })
        // 账号被封禁时直接展示封禁页，不尝试复用旧会话
        if (failure?.variant !== 'disabled' && (await finalizeLogin())) {
          redirectAfterLogin()
          return
        }
        if (failure) {
          openAuthFailurePage(failure)
        }
      }

      try {
        const pendingTransfer = await getOAuthOwnershipTransferStatus()
        if (pendingTransfer?.data?.active || pendingTransfer?.data?.closed) {
          setOwnershipTransfer(pendingTransfer.data)
          setOwnershipError(pendingTransfer.message || '')
          if (pendingTransfer.data.mode && pendingTransfer.data.mode !== mode) {
            setMode(pendingTransfer.data.mode)
          }
          return
        }
        const config: OAuthRequestConfig = isSteam
          ? { skipBusinessError: true, skipErrorHandler: true }
          : {
              params: {
                code: search.code,
                state: search.state,
                error: search.error,
                error_description: search.error_description,
              },
              skipBusinessError: true,
              skipErrorHandler: true,
            }
        // Steam uses OpenID 2.0: forward the full openid.* query string verbatim so the
        // backend ExchangeToken can verify the assertion (there is no authorization code).
        const res = await api.get(
          isSteam
            ? `/api/oauth/steam${window.location.search}`
            : `/api/oauth/${provider}`,
          config
        )
        if (res?.data?.success) {
          const { message } = res.data
          const loginUser = (res.data?.data ?? null) as AuthUser | null
          // Check if this is a bind operation
          if (message === 'bind') {
            clearAuthFailure()
            toast.success(i18next.t('Binding successful!'))
            notifyBindingResult('success')
            if (isBindingFlow) {
              // Close the callback window if we opened a new tab for binding
              closeBindingWindow()
            } else {
              safeNavigate('/_authenticated/profile/')
            }
            return
          }
          // Otherwise it's a login, use payload user if available
          if (loginUser) {
            useAuthStore.getState().auth.setUser(loginUser)
            try {
              if (typeof window !== 'undefined' && loginUser.id != null) {
                window.localStorage.setItem('uid', String(loginUser.id))
              }
            } catch (_error) {
              void _error
            }
            redirectAfterLogin()
            return
          }
          if (await finalizeLogin()) {
            redirectAfterLogin()
            return
          }
          await handleLoginFailure(res?.data)
          return
        }
        if (
          res?.data?.code === 'oauth_ownership_transfer_required' &&
          res?.data?.data
        ) {
          const transfer = res.data.data as OAuthOwnershipTransferView
          setOwnershipTransfer(transfer)
          setOwnershipError('')
          if (transfer.mode && transfer.mode !== mode) setMode(transfer.mode)
          return
        }
        const message = res?.data?.message || 'OAuth failed'
        if (!res?.data?.success && !isBindingFlow) {
          // When logging in with an already bound GitHub account, backend may return this message
          if (message === '该 GitHub 账户已被绑定') {
            if (await finalizeLogin()) {
              redirectAfterLogin()
              return
            }
          }
        }
        if (isBindingFlow) {
          handleBindingFailure(res?.data)
        } else {
          await handleLoginFailure(res?.data)
        }
        return
      } catch (error) {
        if (isBindingFlow) {
          handleBindingFailure(error)
          return
        }
        await handleLoginFailure(error)
        return
      }
    })()
  }, [mode, navigate, provider, search])

  const sendOwnershipCode = async () => {
    setIsSendingCode(true)
    setOwnershipError('')
    try {
      const response = await sendOAuthOwnershipTransferCode()
      if (response.data) setOwnershipTransfer(response.data)
      if (!response.success) setOwnershipError(response.message)
    } catch (error) {
      setOwnershipError(
        error instanceof Error ? error.message : i18next.t('OAuth failed')
      )
    } finally {
      setIsSendingCode(false)
    }
  }

  const confirmOwnership = async (verificationCode: string) => {
    setIsConfirming(true)
    setOwnershipError('')
    try {
      const response = await confirmOAuthOwnershipTransfer(verificationCode)
      if (!response?.success) {
        if (response?.data) {
          setOwnershipTransfer(response.data as OAuthOwnershipTransferView)
        }
        setOwnershipError(response?.message || i18next.t('Verification failed'))
        return
      }

      const data = response?.data as
        | (AuthUser & { action?: string })
        | undefined
      if (data?.action === 'bind') {
        try {
          window.localStorage.setItem(
            OAUTH_BIND_STORAGE_KEY,
            JSON.stringify({
              provider,
              status: 'success',
              timestamp: Date.now(),
            })
          )
        } catch (_error) {
          void _error
        }
        toast.success(i18next.t('Ownership transfer completed'))
        window.close()
        setTimeout(() => {
          if (!window.closed) {
            window.location.replace('/_authenticated/profile/')
          }
        }, 200)
        return
      }

      if (data?.id != null) {
        useAuthStore.getState().auth.setUser(data)
        window.localStorage.setItem('uid', String(data.id))
      }
      toast.success(i18next.t('Ownership transfer completed'))
      navigate({
        to: (search?.redirect || '/dashboard') as never,
        replace: true,
      })
    } catch (error) {
      setOwnershipError(
        error instanceof Error ? error.message : i18next.t('OAuth failed')
      )
    } finally {
      setIsConfirming(false)
    }
  }

  return (
    <OAuthCallbackScreen
      provider={provider}
      mode={mode}
      ownershipTransfer={ownershipTransfer}
      ownershipError={ownershipError}
      isSendingCode={isSendingCode}
      isConfirming={isConfirming}
      onSendCode={sendOwnershipCode}
      onConfirm={confirmOwnership}
      onReturn={() => navigate({ to: '/sign-in', replace: true })}
    />
  )
}

export const Route = createFileRoute('/oauth/$provider')({
  component: OAuthCallback,
})
