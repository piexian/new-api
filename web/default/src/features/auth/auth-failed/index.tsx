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
import { useNavigate } from '@tanstack/react-router'
import {
  Home,
  LogIn,
  RotateCcw,
  ShieldAlert,
  ShieldBan,
  UserRound,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Markdown } from '@/components/ui/markdown'
import {
  AUTH_FAILURE_EVENT,
  clearAuthFailure,
  readAuthFailure,
  type AuthFailurePayload,
} from '@/lib/auth-failure'

import { AuthLayout } from '../auth-layout'

function hasContent(value: unknown): value is string {
  return typeof value === 'string' && value.trim().length > 0
}

function getMethodLabel(method: string | undefined, t: (k: string) => string) {
  if (!method) return ''
  const map: Record<string, string> = {
    password: t('Password'),
    passkey: 'Passkey',
    '2fa': t('Two-factor authentication'),
    github: 'GitHub',
    discord: 'Discord',
    oidc: 'OIDC',
    linuxdo: 'LinuxDO',
    nodeloc: 'NodeLoc',
    qq: 'QQ',
    steam: 'Steam',
    telegram: 'Telegram',
    wechat: t('WeChat'),
  }
  return map[method.toLowerCase()] ?? method
}

function getFailureCategoryLabel(
  code: string | undefined,
  t: (k: string) => string
) {
  switch (code) {
    case 'oauth_github_account_too_young':
    case 'oauth_trust_level_low':
      return t('Account requirement')
    case 'oauth_register_disabled':
    case 'password_login_disabled':
    case 'oauth_not_enabled':
      return t('Sign-in method restricted')
    case 'oauth_access_denied':
      return t('Authorization cancelled')
    case 'oauth_state_invalid':
      return t('Session expired')
    case 'oauth_email_repair_required':
    case 'oauth_email_already_bound':
    case 'oauth_ownership_transfer_unavailable':
    case 'oauth_already_bound':
      return t('Account conflict')
    case 'oauth_user_deleted':
      return t('Account unavailable')
    case 'browser_env_invalid':
      return t('Environment restricted')
    case 'ip_banned':
      return t('IP restricted')
    default:
      return t('Authentication error')
  }
}

export function AuthFailed() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [payload, setPayload] = useState<AuthFailurePayload | null>(() =>
    readAuthFailure()
  )

  useEffect(() => {
    const handleEvent = (event: Event) => {
      const detail = (event as CustomEvent<AuthFailurePayload>).detail
      if (detail) setPayload(detail)
    }
    window.addEventListener(AUTH_FAILURE_EVENT, handleEvent)
    return () => {
      window.removeEventListener(AUTH_FAILURE_EVENT, handleEvent)
    }
  }, [])

  const isDisabled = payload?.variant === 'disabled'
  const isBindMode = payload?.mode === 'bind'

  const accountMeta = useMemo(() => {
    const items: string[] = []
    if (
      payload?.userId !== undefined &&
      payload.userId !== null &&
      String(payload.userId).trim() !== '' &&
      String(payload.userId) !== '0'
    ) {
      items.push(`ID: ${payload.userId}`)
    }
    if (hasContent(payload?.username)) {
      items.push(payload.username.trim())
    }
    return items.join(' · ')
  }, [payload?.userId, payload?.username])

  const banMeta = useMemo(() => {
    if (payload?.disabledUntil && payload.disabledUntil > 0) {
      return {
        type: t('Temporary ban'),
        until: new Intl.DateTimeFormat(undefined, {
          dateStyle: 'medium',
          timeStyle: 'medium',
        }).format(new Date(payload.disabledUntil * 1000)),
      }
    }
    return { type: t('Permanent ban'), until: '' }
  }, [payload?.disabledUntil, t])

  const methodLabel = useMemo(
    () => getMethodLabel(payload?.method, t),
    [payload?.method, t]
  )

  const categoryLabel = useMemo(
    () => getFailureCategoryLabel(payload?.code, t),
    [payload?.code, t]
  )

  const detailContent = useMemo(() => {
    if (!payload) {
      return t(
        'No recent sign-in error details were found. You can return to the home page or try signing in again.'
      )
    }
    if (isDisabled) {
      if (hasContent(payload.reason)) return payload.reason.trim()
      if (hasContent(payload.message)) return payload.message.trim()
      return t('This account has been disabled.')
    }
    if (hasContent(payload.reason)) return payload.reason.trim()
    if (hasContent(payload.message)) return payload.message.trim()
    return t('Unable to complete sign-in. Please try again later.')
  }, [isDisabled, payload, t])

  const title = useMemo(() => {
    if (hasContent(payload?.title)) return payload.title.trim()
    if (isDisabled) return t('Account disabled')
    if (isBindMode) return t('Account binding failed')
    return t('Sign-in failed')
  }, [isBindMode, isDisabled, payload?.title, t])

  const subtitle = useMemo(() => {
    if (isDisabled) {
      return t('Access to this account has been restricted.')
    }
    if (isBindMode) {
      return methodLabel
        ? t('Unable to link your {{method}} account.', { method: methodLabel })
        : t('Unable to link the external account.')
    }
    return methodLabel
      ? t('Unable to complete sign-in via {{method}}.', {
          method: methodLabel,
        })
      : t('Unable to complete sign-in.')
  }, [isBindMode, isDisabled, methodLabel, t])

  const handleGoHome = () => {
    clearAuthFailure()
    navigate({ to: '/', replace: true })
  }

  const handleSecondaryAction = () => {
    clearAuthFailure()
    if (isBindMode) {
      if (typeof window !== 'undefined' && window.opener) {
        window.close()
        return
      }
      navigate({ to: '/profile' as never, replace: true })
      return
    }
    navigate({ to: '/sign-in', replace: true })
  }

  const secondaryLabel = useMemo(() => {
    if (isBindMode) {
      return typeof window !== 'undefined' && window.opener
        ? t('Close window')
        : t('Back to Profile')
    }
    return isDisabled ? t('Switch Account') : t('Sign in again')
  }, [isBindMode, isDisabled, t])

  return (
    <AuthLayout contentClassName='sm:w-full sm:max-w-[620px]'>
      <Card className='border-border/80 shadow-sm'>
        <CardContent className='space-y-6 p-6 sm:p-8'>
          <div className='flex flex-col items-center space-y-3 text-center'>
            <div
              className={
                isDisabled
                  ? 'bg-destructive/10 text-destructive flex h-14 w-14 items-center justify-center rounded-2xl'
                  : 'flex h-14 w-14 items-center justify-center rounded-2xl bg-amber-500/10 text-amber-600 dark:text-amber-400'
              }
            >
              {isDisabled ? (
                <ShieldBan className='h-7 w-7' />
              ) : (
                <ShieldAlert className='h-7 w-7' />
              )}
            </div>
            <div className='space-y-1.5'>
              <h2 className='text-2xl font-semibold tracking-tight'>{title}</h2>
              <p className='text-muted-foreground text-sm'>{subtitle}</p>
            </div>
            {accountMeta && (
              <Badge variant='outline' className='gap-1.5 px-2.5 py-1 text-xs'>
                <UserRound className='h-3.5 w-3.5' />
                <span>{accountMeta}</span>
              </Badge>
            )}
          </div>

          {isDisabled ? (
            <div
              className={
                banMeta.until
                  ? 'bg-muted/40 grid gap-3 rounded-lg border p-3.5 text-sm sm:grid-cols-2'
                  : 'bg-muted/40 grid gap-3 rounded-lg border p-3.5 text-sm'
              }
            >
              <div>
                <div className='text-muted-foreground text-xs'>
                  {t('Ban type')}
                </div>
                <div className='mt-0.5 font-medium'>{banMeta.type}</div>
              </div>
              {banMeta.until && (
                <div>
                  <div className='text-muted-foreground text-xs'>
                    {t('Automatically unbans at')}
                  </div>
                  <div className='mt-0.5 font-medium'>{banMeta.until}</div>
                </div>
              )}
            </div>
          ) : (
            payload && (
              <div
                className={
                  methodLabel
                    ? 'bg-muted/40 grid gap-3 rounded-lg border p-3.5 text-sm sm:grid-cols-2'
                    : 'bg-muted/40 grid gap-3 rounded-lg border p-3.5 text-sm'
                }
              >
                {methodLabel && (
                  <div>
                    <div className='text-muted-foreground text-xs'>
                      {t('Sign-in method')}
                    </div>
                    <div className='mt-0.5 font-medium'>{methodLabel}</div>
                  </div>
                )}
                <div>
                  <div className='text-muted-foreground text-xs'>
                    {t('Failure category')}
                  </div>
                  <div className='mt-0.5 font-medium'>{categoryLabel}</div>
                </div>
              </div>
            )
          )}

          <div className='space-y-2'>
            <div className='text-muted-foreground text-xs font-medium'>
              {isDisabled ? t('Ban reason & details') : t('Failure reason')}
            </div>
            <div className='bg-muted/20 max-h-[min(50dvh,28rem)] overflow-y-auto rounded-lg border p-4 text-sm leading-relaxed'>
              {isDisabled ? (
                <Markdown className='prose-neutral dark:prose-invert'>
                  {detailContent}
                </Markdown>
              ) : (
                <p className='break-words whitespace-pre-wrap'>
                  {detailContent}
                </p>
              )}
            </div>
          </div>

          <div className='flex flex-col gap-3 pt-1 sm:flex-row'>
            <Button
              type='button'
              className='w-full flex-1 gap-2'
              onClick={handleGoHome}
            >
              <Home className='h-4 w-4' />
              {t('Back to Home')}
            </Button>
            <Button
              type='button'
              variant='outline'
              className='w-full flex-1 gap-2'
              onClick={handleSecondaryAction}
            >
              {isDisabled ? (
                <LogIn className='h-4 w-4' />
              ) : (
                <RotateCcw className='h-4 w-4' />
              )}
              {secondaryLabel}
            </Button>
          </div>
        </CardContent>
      </Card>
    </AuthLayout>
  )
}
