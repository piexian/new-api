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
  AlertTriangle,
  Loader2,
  LogOut,
  MonitorSmartphone,
  RefreshCw,
} from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { TitledCard } from '@/components/ui/titled-card'
import dayjs from '@/lib/dayjs'
import { useAuthStore } from '@/stores/auth-store'

import {
  getSelfSessions,
  revokeOtherSelfSessions,
  revokeSelfSession,
} from '../api'
import type { UserSessionItem } from '../types'

interface ActiveSessionsCardProps {
  loading: boolean
}

export function ActiveSessionsCard({
  loading: pageLoading,
}: ActiveSessionsCardProps) {
  const { t } = useTranslation()
  const [sessions, setSessions] = useState<UserSessionItem[]>([])
  const [loading, setLoading] = useState(true)
  const [revokingId, setRevokingId] = useState<string | null>(null)
  const [revokingOthers, setRevokingOthers] = useState(false)
  const [revokeOthersOpen, setRevokeOthersOpen] = useState(false)

  const fetchSessions = useCallback(async () => {
    try {
      setLoading(true)
      const res = await getSelfSessions(false)
      if (res.success && Array.isArray(res.data)) {
        setSessions(res.data)
      } else {
        toast.error(res.message || t('Failed to load active sessions'))
      }
    } catch {
      toast.error(t('Failed to load active sessions'))
    } finally {
      setLoading(false)
    }
  }, [t])

  useEffect(() => {
    void fetchSessions()
  }, [fetchSessions])

  const handleRevokeOne = async (item: UserSessionItem) => {
    try {
      setRevokingId(item.session_id)
      const res = await revokeSelfSession(item.session_id)
      if (res.success) {
        if (item.is_current) {
          useAuthStore.getState().auth.reset()
          window.location.assign('/sign-in')
          return
        }
        toast.success(t('Session signed out'))
        await fetchSessions()
      } else {
        toast.error(res.message || t('Failed to revoke session'))
      }
    } catch {
      toast.error(t('Failed to revoke session'))
    } finally {
      setRevokingId(null)
    }
  }

  const handleRevokeOthers = async () => {
    try {
      setRevokingOthers(true)
      const res = await revokeOtherSelfSessions()
      if (res.success) {
        const count = res.data?.revoked_count ?? 0
        toast.success(t('Signed out {{count}} other session(s)', { count }))
        setRevokeOthersOpen(false)
        await fetchSessions()
      } else {
        toast.error(res.message || t('Failed to revoke other sessions'))
      }
    } catch {
      toast.error(t('Failed to revoke other sessions'))
    } finally {
      setRevokingOthers(false)
    }
  }

  if (pageLoading) {
    return (
      <Card data-card-hover='false' className='gap-0 overflow-hidden py-0'>
        <CardHeader className='border-b p-3 !pb-3 sm:p-5 sm:!pb-5'>
          <Skeleton className='h-6 w-36' />
          <Skeleton className='mt-2 h-4 w-56' />
        </CardHeader>
        <CardContent className='space-y-3 p-3 sm:p-5'>
          <Skeleton className='h-16 w-full' />
          <Skeleton className='h-16 w-full' />
        </CardContent>
      </Card>
    )
  }

  const otherActiveCount = sessions.filter((s) => !s.is_current).length

  const renderSessionsBody = () => {
    if (loading && sessions.length === 0) {
      return (
        <div className='space-y-3'>
          <Skeleton className='h-16 w-full' />
          <Skeleton className='h-16 w-full' />
        </div>
      )
    }
    if (sessions.length === 0) {
      return (
        <p className='text-muted-foreground py-4 text-center text-sm'>
          {t('No active sessions found')}
        </p>
      )
    }
    return (
      <div className='space-y-2.5'>
        {sessions.map((item) => {
          const hasIpDrift = item.ip_change_count > 0
          const hasUaDrift = item.ua_change_count > 0
          const lastSeen = item.last_seen_at
            ? dayjs.unix(item.last_seen_at).format('YYYY-MM-DD HH:mm:ss')
            : '-'
          const createdAt = item.created_at
            ? dayjs.unix(item.created_at).format('YYYY-MM-DD HH:mm:ss')
            : '-'

          return (
            <div
              key={item.session_id}
              className='flex flex-col justify-between gap-3 rounded-lg border p-3 sm:flex-row sm:items-center'
            >
              <div className='min-w-0 flex-1 space-y-1'>
                <div className='flex flex-wrap items-center gap-1.5'>
                  <span className='font-mono text-xs font-medium'>
                    {item.last_ip || item.created_ip || '-'}
                  </span>
                  {item.is_current && (
                    <Badge variant='default' className='text-xs'>
                      {t('Current Session')}
                    </Badge>
                  )}
                  {item.login_method && (
                    <Badge variant='secondary' className='text-xs'>
                      {item.login_method}
                    </Badge>
                  )}
                  {hasIpDrift && (
                    <Badge
                      variant='outline'
                      className='gap-1 border-amber-500/40 text-xs text-amber-600 dark:text-amber-400'
                    >
                      <AlertTriangle className='h-3 w-3' />
                      {t('IP changed {{count}}x', {
                        count: item.ip_change_count,
                      })}
                    </Badge>
                  )}
                  {hasUaDrift && (
                    <Badge
                      variant='outline'
                      className='gap-1 border-amber-500/40 text-xs text-amber-600 dark:text-amber-400'
                    >
                      <AlertTriangle className='h-3 w-3' />
                      {t('UA changed {{count}}x', {
                        count: item.ua_change_count,
                      })}
                    </Badge>
                  )}
                </div>
                <p
                  className='text-muted-foreground truncate text-xs'
                  title={item.last_ua || item.created_ua}
                >
                  {item.last_ua || item.created_ua || '-'}
                </p>
                <div className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-xs'>
                  <span>
                    {t('Signed in')}: {createdAt}
                    {item.created_ip &&
                    item.last_ip &&
                    item.created_ip !== item.last_ip
                      ? ` (${item.created_ip})`
                      : ''}
                  </span>
                  <span>
                    {t('Last active')}: {lastSeen}
                  </span>
                </div>
              </div>
              <div className='shrink-0'>
                <Button
                  type='button'
                  variant={item.is_current ? 'destructive' : 'outline'}
                  size='sm'
                  disabled={revokingId === item.session_id}
                  onClick={() => void handleRevokeOne(item)}
                  className='gap-1.5'
                >
                  {revokingId === item.session_id ? (
                    <Loader2 className='h-3.5 w-3.5 animate-spin' />
                  ) : (
                    <LogOut className='h-3.5 w-3.5' />
                  )}
                  {t('Sign Out')}
                </Button>
              </div>
            </div>
          )
        })}
      </div>
    )
  }

  return (
    <>
      <TitledCard
        title={t('Active Sessions')}
        description={t(
          'Review devices signed into your account and sign out unrecognized sessions'
        )}
        icon={<MonitorSmartphone className='h-4 w-4' />}
        iconTone='primary'
        disableHoverEffect
        action={
          <div className='flex items-center gap-2'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={() => void fetchSessions()}
              disabled={loading}
              className='gap-1.5'
            >
              <RefreshCw
                className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`}
              />
              {t('Refresh')}
            </Button>
            <Button
              type='button'
              variant='destructive'
              size='sm'
              onClick={() => setRevokeOthersOpen(true)}
              disabled={otherActiveCount === 0 || revokingOthers}
              className='gap-1.5'
            >
              <LogOut className='h-3.5 w-3.5' />
              {t('Sign Out Other Sessions')}
            </Button>
          </div>
        }
      >
        {renderSessionsBody()}
      </TitledCard>

      <ConfirmDialog
        open={revokeOthersOpen}
        onOpenChange={setRevokeOthersOpen}
        title={t('Sign Out Other Sessions')}
        desc={t(
          'Sign out all {{count}} other active session(s)? Those devices will need to sign in again.',
          { count: otherActiveCount }
        )}
        confirmText={t('Sign Out Other Sessions')}
        destructive
        isLoading={revokingOthers}
        handleConfirm={handleRevokeOthers}
      />
    </>
  )
}
