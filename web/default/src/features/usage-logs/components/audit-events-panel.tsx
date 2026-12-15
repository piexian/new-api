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
import { Eye, RefreshCw, RotateCcw, Search } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import dayjs from '@/lib/dayjs'

import { getAuditEvents } from '../api'
import type { AuditEvent, GetAuditEventsParams } from '../types'

const CATEGORY_OPTIONS = [
  'auth',
  'credential',
  'account',
  'session',
  'admin',
  'finance',
  'data_access',
  'risk',
] as const

const OUTCOME_OPTIONS = [
  'success',
  'failure',
  'blocked',
  'challenge',
  'error',
] as const

const CATEGORY_LABEL_KEYS: Record<string, string> = {
  auth: 'Authentication',
  credential: 'Credential',
  account: 'Account',
  session: 'Session',
  admin: 'Administration',
  finance: 'Finance',
  data_access: 'Data Access',
  risk: 'Risk Control',
}

const OUTCOME_LABEL_KEYS: Record<string, string> = {
  success: 'Success',
  failure: 'Failure',
  blocked: 'Blocked',
  challenge: 'Challenge',
  error: 'Error',
}

interface FilterState {
  category: string
  outcome: string
  action: string
  userId: string
  ip: string
  requestId: string
  keyword: string
}

const EMPTY_FILTERS: FilterState = {
  category: 'all',
  outcome: 'all',
  action: '',
  userId: '',
  ip: '',
  requestId: '',
  keyword: '',
}

function outcomeBadgeClass(outcome: string): string {
  switch (outcome) {
    case 'success':
      return 'border-emerald-500/40 text-emerald-600 dark:text-emerald-400'
    case 'failure':
    case 'blocked':
      return 'border-rose-500/40 text-rose-600 dark:text-rose-400'
    case 'challenge':
    case 'error':
      return 'border-amber-500/40 text-amber-600 dark:text-amber-400'
    default:
      return ''
  }
}

function formatJsonDetails(raw: string): string {
  if (!raw) return '-'
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

export function AuditEventsPanel() {
  const { t } = useTranslation()
  const [filters, setFilters] = useState<FilterState>(EMPTY_FILTERS)
  const [appliedFilters, setAppliedFilters] =
    useState<FilterState>(EMPTY_FILTERS)
  const [page, setPage] = useState(1)
  const [pageSize] = useState(20)
  const [items, setItems] = useState<AuditEvent[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [selectedEvent, setSelectedEvent] = useState<AuditEvent | null>(null)

  const loadEvents = useCallback(
    async (nextPage: number, nextFilters: FilterState) => {
      try {
        setLoading(true)
        const params: GetAuditEventsParams = {
          p: nextPage,
          page_size: pageSize,
        }
        if (nextFilters.category !== 'all') {
          params.category = nextFilters.category
        }
        if (nextFilters.outcome !== 'all') {
          params.outcome = nextFilters.outcome
        }
        if (nextFilters.action.trim()) {
          params.action = nextFilters.action.trim()
        }
        if (nextFilters.userId.trim()) {
          const parsedId = Number(nextFilters.userId.trim())
          if (Number.isInteger(parsedId) && parsedId > 0) {
            params.user_id = parsedId
          }
        }
        if (nextFilters.ip.trim()) {
          params.ip = nextFilters.ip.trim()
        }
        if (nextFilters.requestId.trim()) {
          params.request_id = nextFilters.requestId.trim()
        }
        if (nextFilters.keyword.trim()) {
          params.keyword = nextFilters.keyword.trim()
        }

        const res = await getAuditEvents(params)
        if (res.success && res.data) {
          setItems(res.data.items ?? [])
          setTotal(res.data.total ?? 0)
        } else {
          toast.error(res.message || t('Failed to load audit events'))
        }
      } catch {
        toast.error(t('Failed to load audit events'))
      } finally {
        setLoading(false)
      }
    },
    [pageSize, t]
  )

  useEffect(() => {
    void loadEvents(page, appliedFilters)
  }, [page, appliedFilters, loadEvents])

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault()
    setPage(1)
    setAppliedFilters({ ...filters })
  }

  const handleReset = () => {
    setFilters(EMPTY_FILTERS)
    setPage(1)
    setAppliedFilters(EMPTY_FILTERS)
  }

  const totalPages = Math.max(1, Math.ceil(total / pageSize))

  const skeletonKeys = ['sk-1', 'sk-2', 'sk-3', 'sk-4', 'sk-5', 'sk-6']

  const renderTableRows = () => {
    if (loading && items.length === 0) {
      return skeletonKeys.map((key) => (
        <TableRow key={key}>
          <TableCell colSpan={9}>
            <Skeleton className='h-6 w-full' />
          </TableCell>
        </TableRow>
      ))
    }
    if (items.length === 0) {
      return (
        <TableRow>
          <TableCell
            colSpan={9}
            className='text-muted-foreground py-10 text-center text-sm'
          >
            {t('No audit events found')}
          </TableCell>
        </TableRow>
      )
    }
    return items.map((event) => (
      <TableRow key={event.id}>
        <TableCell className='font-mono text-xs whitespace-nowrap'>
          {event.created_at
            ? dayjs.unix(event.created_at).format('YYYY-MM-DD HH:mm:ss')
            : '-'}
        </TableCell>
        <TableCell>
          <Badge variant='secondary' className='font-mono text-xs'>
            {t(CATEGORY_LABEL_KEYS[event.category] ?? event.category)}
          </Badge>
        </TableCell>
        <TableCell>
          <Badge
            variant='outline'
            className={`font-mono text-xs ${outcomeBadgeClass(event.outcome)}`}
          >
            {t(OUTCOME_LABEL_KEYS[event.outcome] ?? event.outcome)}
          </Badge>
        </TableCell>
        <TableCell className='text-xs'>
          {event.action_label || event.action}
        </TableCell>
        <TableCell className='text-xs'>
          {event.actor_username || event.actor_user_id > 0 ? (
            <div>
              <span className='font-medium'>
                {event.actor_username || `#${event.actor_user_id}`}
              </span>
              {event.actor_user_id > 0 && event.actor_username && (
                <span className='text-muted-foreground ml-1'>
                  #{event.actor_user_id}
                </span>
              )}
            </div>
          ) : (
            '-'
          )}
        </TableCell>
        <TableCell className='text-xs'>
          {event.target_username || event.target_user_id > 0 ? (
            <div>
              <span className='font-medium'>
                {event.target_username || `#${event.target_user_id}`}
              </span>
              {event.target_user_id > 0 && event.target_username && (
                <span className='text-muted-foreground ml-1'>
                  #{event.target_user_id}
                </span>
              )}
            </div>
          ) : (
            '-'
          )}
        </TableCell>
        <TableCell className='font-mono text-xs'>{event.ip || '-'}</TableCell>
        <TableCell className='max-w-xs truncate text-xs'>
          <span title={event.summary}>{event.summary || '-'}</span>
        </TableCell>
        <TableCell className='text-right'>
          <Button
            type='button'
            size='icon-sm'
            variant='ghost'
            onClick={() => setSelectedEvent(event)}
            aria-label={t('View Details')}
          >
            <Eye className='h-4 w-4' />
          </Button>
        </TableCell>
      </TableRow>
    ))
  }

  return (
    <div className='flex h-full min-h-0 flex-col gap-3'>
      <form
        onSubmit={handleSearch}
        className='flex flex-wrap items-center gap-2 rounded-lg border p-3'
      >
        <Select
          value={filters.category}
          onValueChange={(value) =>
            setFilters((prev) => ({ ...prev, category: value || 'all' }))
          }
        >
          <SelectTrigger className='w-36'>
            <SelectValue placeholder={t('Category')} />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('All Categories')}</SelectItem>
            {CATEGORY_OPTIONS.map((cat) => (
              <SelectItem key={cat} value={cat}>
                {t(CATEGORY_LABEL_KEYS[cat] ?? cat)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <Select
          value={filters.outcome}
          onValueChange={(value) =>
            setFilters((prev) => ({ ...prev, outcome: value || 'all' }))
          }
        >
          <SelectTrigger className='w-32'>
            <SelectValue placeholder={t('Outcome')} />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('All Outcomes')}</SelectItem>
            {OUTCOME_OPTIONS.map((outcome) => (
              <SelectItem key={outcome} value={outcome}>
                {t(OUTCOME_LABEL_KEYS[outcome] ?? outcome)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <Input
          value={filters.action}
          onChange={(e) =>
            setFilters((prev) => ({ ...prev, action: e.target.value }))
          }
          placeholder={t('Action (e.g. token.key_view)')}
          className='w-48'
        />

        <Input
          value={filters.userId}
          onChange={(e) =>
            setFilters((prev) => ({ ...prev, userId: e.target.value }))
          }
          placeholder={t('User ID')}
          className='w-28'
        />

        <Input
          value={filters.ip}
          onChange={(e) =>
            setFilters((prev) => ({ ...prev, ip: e.target.value }))
          }
          placeholder={t('IP Address')}
          className='w-36'
        />

        <Input
          value={filters.requestId}
          onChange={(e) =>
            setFilters((prev) => ({ ...prev, requestId: e.target.value }))
          }
          placeholder={t('Request ID')}
          className='w-40'
        />

        <Input
          value={filters.keyword}
          onChange={(e) =>
            setFilters((prev) => ({ ...prev, keyword: e.target.value }))
          }
          placeholder={t('Keyword')}
          className='w-40'
        />

        <div className='flex items-center gap-1.5'>
          <Button type='submit' size='sm' className='gap-1.5'>
            <Search className='h-3.5 w-3.5' />
            {t('Search')}
          </Button>
          <Button
            type='button'
            size='sm'
            variant='outline'
            onClick={handleReset}
            className='gap-1.5'
          >
            <RotateCcw className='h-3.5 w-3.5' />
            {t('Reset')}
          </Button>
          <Button
            type='button'
            size='sm'
            variant='outline'
            onClick={() => void loadEvents(page, appliedFilters)}
            disabled={loading}
            className='gap-1.5'
          >
            <RefreshCw
              className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`}
            />
            {t('Refresh')}
          </Button>
        </div>
      </form>

      <div className='min-h-0 flex-1 overflow-auto rounded-lg border'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className='w-40'>{t('Time')}</TableHead>
              <TableHead className='w-28'>{t('Category')}</TableHead>
              <TableHead className='w-24'>{t('Outcome')}</TableHead>
              <TableHead className='w-44'>{t('Action')}</TableHead>
              <TableHead className='w-36'>{t('Actor')}</TableHead>
              <TableHead className='w-36'>{t('Target')}</TableHead>
              <TableHead className='w-32'>{t('IP Address')}</TableHead>
              <TableHead>{t('Summary')}</TableHead>
              <TableHead className='w-16 text-right'>{t('Details')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>{renderTableRows()}</TableBody>
        </Table>
      </div>

      <div className='flex items-center justify-between text-xs'>
        <span className='text-muted-foreground'>
          {t('Total {{total}} records', { total })}
        </span>
        <div className='flex items-center gap-2'>
          <Button
            type='button'
            size='sm'
            variant='outline'
            disabled={page <= 1 || loading}
            onClick={() => setPage((p) => Math.max(1, p - 1))}
          >
            {t('Previous')}
          </Button>
          <span className='font-mono'>
            {page} / {totalPages}
          </span>
          <Button
            type='button'
            size='sm'
            variant='outline'
            disabled={page >= totalPages || loading}
            onClick={() => setPage((p) => p + 1)}
          >
            {t('Next')}
          </Button>
        </div>
      </div>

      <Dialog
        open={selectedEvent !== null}
        onOpenChange={(open) => {
          if (!open) setSelectedEvent(null)
        }}
      >
        <DialogContent className='max-h-[90vh] gap-0 overflow-hidden p-0 sm:max-w-2xl'>
          <DialogHeader className='border-b px-4 py-3'>
            <DialogTitle>{t('Audit Event Details')}</DialogTitle>
            <DialogDescription className='font-mono text-xs'>
              {selectedEvent?.action_label || selectedEvent?.action}
            </DialogDescription>
          </DialogHeader>
          {selectedEvent && (
            <div className='max-h-[calc(90vh-5rem)] space-y-3 overflow-y-auto p-4 text-xs'>
              <div className='grid grid-cols-1 gap-2 sm:grid-cols-2'>
                <div>
                  <span className='text-muted-foreground'>{t('Time')}: </span>
                  <span className='font-mono'>
                    {dayjs
                      .unix(selectedEvent.created_at)
                      .format('YYYY-MM-DD HH:mm:ss')}
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>
                    {t('Request ID')}:{' '}
                  </span>
                  <span className='font-mono'>
                    {selectedEvent.request_id || '-'}
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>
                    {t('Category')} / {t('Outcome')}:{' '}
                  </span>
                  <span className='font-mono'>
                    {t(
                      CATEGORY_LABEL_KEYS[selectedEvent.category] ??
                        selectedEvent.category
                    )}{' '}
                    /{' '}
                    {t(
                      OUTCOME_LABEL_KEYS[selectedEvent.outcome] ??
                        selectedEvent.outcome
                    )}
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>{t('Action')}: </span>
                  <span>
                    {selectedEvent.action_label || '-'}
                    <span className='text-muted-foreground ml-1 font-mono'>
                      {selectedEvent.action}
                    </span>
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>
                    {t('Auth Method')}:{' '}
                  </span>
                  <span className='font-mono'>
                    {selectedEvent.auth_method_label ||
                      selectedEvent.auth_method ||
                      '-'}
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>{t('Actor')}: </span>
                  <span>
                    {selectedEvent.actor_username || '-'} (ID:{' '}
                    {selectedEvent.actor_user_id})
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>{t('Target')}: </span>
                  <span>
                    {selectedEvent.target_username || '-'} (ID:{' '}
                    {selectedEvent.target_user_id})
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>
                    {t('IP Address')}:{' '}
                  </span>
                  <span className='font-mono'>{selectedEvent.ip || '-'}</span>
                </div>
                <div>
                  <span className='text-muted-foreground'>
                    {t('Peer IP')}:{' '}
                  </span>
                  <span className='font-mono'>
                    {selectedEvent.peer_ip || '-'}
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>
                    {t('HTTP Route')}:{' '}
                  </span>
                  <span className='font-mono'>
                    {selectedEvent.method}{' '}
                    {selectedEvent.route || selectedEvent.path || '-'} (
                    {selectedEvent.http_status || '-'})
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>CF-Ray: </span>
                  <span className='font-mono'>
                    {selectedEvent.cf_ray || '-'}
                  </span>
                </div>
                <div>
                  <span className='text-muted-foreground'>
                    {t('Resource')}:{' '}
                  </span>
                  <span className='font-mono'>
                    {selectedEvent.resource_type
                      ? `${selectedEvent.resource_type_label || selectedEvent.resource_type}:${selectedEvent.resource_id}`
                      : '-'}
                  </span>
                </div>
              </div>

              <div>
                <p className='text-muted-foreground mb-1'>User-Agent</p>
                <p className='bg-muted rounded p-2 font-mono break-all'>
                  {selectedEvent.user_agent || '-'}
                </p>
              </div>

              <div>
                <p className='text-muted-foreground mb-1'>{t('Summary')}</p>
                <p className='bg-muted rounded p-2 break-words'>
                  {selectedEvent.summary || '-'}
                </p>
              </div>

              <div>
                <p className='text-muted-foreground mb-1'>{t('Details')}</p>
                <pre className='bg-muted max-h-72 overflow-auto rounded p-2 font-mono text-xs'>
                  {formatJsonDetails(selectedEvent.details)}
                </pre>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}
