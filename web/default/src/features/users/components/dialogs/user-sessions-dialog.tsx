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
import { AlertTriangle, Loader2, LogOut, RefreshCw } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import dayjs from '@/lib/dayjs'

import {
  getUserSessions,
  revokeAllUserSessions,
  revokeUserSession,
  type AdminUserSession,
} from '../../api'
import type { User } from '../../types'

interface UserSessionsDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  user: Pick<User, 'id' | 'username'>
}

export function UserSessionsDialog({
  open,
  onOpenChange,
  user,
}: UserSessionsDialogProps) {
  const { t } = useTranslation()
  const [sessions, setSessions] = useState<AdminUserSession[]>([])
  const [loading, setLoading] = useState(false)
  const [includeRevoked, setIncludeRevoked] = useState(true)
  const [revokingId, setRevokingId] = useState<string | null>(null)
  const [revokingAll, setRevokingAll] = useState(false)
  const [confirmAllOpen, setConfirmAllOpen] = useState(false)

  const loadSessions = useCallback(async () => {
    try {
      setLoading(true)
      const res = await getUserSessions(user.id, includeRevoked)
      if (res.success && Array.isArray(res.data)) {
        setSessions(res.data)
      } else {
        toast.error(res.message || t('Failed to load user sessions'))
      }
    } catch {
      toast.error(t('Failed to load user sessions'))
    } finally {
      setLoading(false)
    }
  }, [user.id, includeRevoked, t])

  useEffect(() => {
    if (open) {
      void loadSessions()
    }
  }, [open, loadSessions])

  const handleRevokeOne = async (sessionId: string) => {
    try {
      setRevokingId(sessionId)
      const res = await revokeUserSession(user.id, sessionId)
      if (res.success) {
        toast.success(t('Session revoked'))
        await loadSessions()
      } else {
        toast.error(res.message || t('Failed to revoke session'))
      }
    } catch {
      toast.error(t('Failed to revoke session'))
    } finally {
      setRevokingId(null)
    }
  }

  const handleRevokeAll = async () => {
    try {
      setRevokingAll(true)
      const res = await revokeAllUserSessions(user.id)
      if (res.success) {
        const count = res.data?.revoked_count ?? 0
        toast.success(t('Revoked {{count}} active session(s)', { count }))
        setConfirmAllOpen(false)
        await loadSessions()
      } else {
        toast.error(res.message || t('Failed to revoke sessions'))
      }
    } catch {
      toast.error(t('Failed to revoke sessions'))
    } finally {
      setRevokingAll(false)
    }
  }

  const activeCount = sessions.filter((s) => s.is_active).length

  const renderSessionList = () => {
    if (loading && sessions.length === 0) {
      return (
        <>
          <Skeleton className='h-16 w-full' />
          <Skeleton className='h-16 w-full' />
        </>
      )
    }
    if (sessions.length === 0) {
      return (
        <p className='text-muted-foreground py-8 text-center text-sm'>
          {t('No sessions found')}
        </p>
      )
    }
    return sessions.map((item) => {
      const createdAt = item.created_at
        ? dayjs.unix(item.created_at).format('YYYY-MM-DD HH:mm:ss')
        : '-'
      const lastSeen = item.last_seen_at
        ? dayjs.unix(item.last_seen_at).format('YYYY-MM-DD HH:mm:ss')
        : '-'
      const revokedAt = item.revoked_at
        ? dayjs.unix(item.revoked_at).format('YYYY-MM-DD HH:mm:ss')
        : ''

      return (
        <div
          key={item.session_id}
          className='flex flex-col justify-between gap-3 rounded-lg border p-3 sm:flex-row sm:items-center'
        >
          <div className='min-w-0 flex-1 space-y-1'>
            <div className='flex flex-wrap items-center gap-1.5'>
              <Badge
                variant={item.is_active ? 'default' : 'secondary'}
                className='text-xs'
              >
                {item.is_active ? t('Active') : t('Revoked')}
              </Badge>
              {item.login_method && (
                <Badge variant='outline' className='text-xs'>
                  {item.login_method}
                </Badge>
              )}
              <span className='font-mono text-xs font-medium'>
                {item.last_ip || item.created_ip || '-'}
              </span>
              {item.ip_change_count > 0 && (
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
              {item.ua_change_count > 0 && (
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
              {revokedAt && (
                <span>
                  {t('Revoked')}: {revokedAt}
                  {item.revoked_reason ? ` (${item.revoked_reason})` : ''}
                </span>
              )}
            </div>
          </div>
          {item.is_active && (
            <div className='shrink-0'>
              <Button
                type='button'
                size='sm'
                variant='outline'
                disabled={revokingId === item.session_id}
                onClick={() => void handleRevokeOne(item.session_id)}
                className='gap-1.5'
              >
                {revokingId === item.session_id ? (
                  <Loader2 className='h-3.5 w-3.5 animate-spin' />
                ) : (
                  <LogOut className='h-3.5 w-3.5' />
                )}
                {t('Revoke')}
              </Button>
            </div>
          )}
        </div>
      )
    })
  }

  return (
    <>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className='max-h-[90vh] gap-0 overflow-hidden p-0 sm:max-w-3xl'>
          <DialogHeader className='border-b px-4 py-3'>
            <DialogTitle>{t('Manage Sessions')}</DialogTitle>
            <DialogDescription>
              {user.username} (ID: {user.id})
            </DialogDescription>
          </DialogHeader>
          <div className='flex flex-wrap items-center justify-between gap-2 border-b px-4 py-2.5'>
            <div className='flex items-center gap-2'>
              <Button
                type='button'
                size='sm'
                variant={includeRevoked ? 'secondary' : 'outline'}
                onClick={() => setIncludeRevoked((prev) => !prev)}
              >
                {includeRevoked
                  ? t('Showing All Sessions')
                  : t('Active Sessions Only')}
              </Button>
              <Button
                type='button'
                size='sm'
                variant='outline'
                onClick={() => void loadSessions()}
                disabled={loading}
                className='gap-1.5'
              >
                <RefreshCw
                  className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`}
                />
                {t('Refresh')}
              </Button>
            </div>
            <Button
              type='button'
              size='sm'
              variant='destructive'
              disabled={activeCount === 0 || revokingAll}
              onClick={() => setConfirmAllOpen(true)}
              className='gap-1.5'
            >
              <LogOut className='h-3.5 w-3.5' />
              {t('Force Sign Out All')}
            </Button>
          </div>
          <div className='max-h-[calc(90vh-9rem)] space-y-2.5 overflow-y-auto p-4'>
            {renderSessionList()}
          </div>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={confirmAllOpen}
        onOpenChange={setConfirmAllOpen}
        title={t('Force Sign Out All')}
        desc={t(
          'Revoke all {{count}} active session(s) for {{username}}? The user will be signed out immediately.',
          { count: activeCount, username: user.username }
        )}
        confirmText={t('Force Sign Out All')}
        destructive
        isLoading={revokingAll}
        handleConfirm={handleRevokeAll}
      />
    </>
  )
}
