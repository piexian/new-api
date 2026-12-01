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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import {
  Ban,
  CheckCircle2,
  Eye,
  Fingerprint,
  Plus,
  RotateCcw,
  Search,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { CompactDateTimeRangePicker } from '@/features/usage-logs/components/compact-date-time-range-picker'

import {
  banSharedSessionUsers,
  deleteSessionRiskPass,
  getSessionRiskConfig,
  getSessionRiskPasses,
  getSharedSessions,
  passSharedSession,
  updateSessionRiskRecording,
  type SessionRiskItem,
  type SessionRiskKind,
  type SessionRiskPassInfo,
} from '../api'

const PAGE_SIZE = 10

function defaultDateRange(): { start?: Date; end?: Date } {
  return {
    start: dayjs().subtract(29, 'day').startOf('day').toDate(),
    end: dayjs().endOf('day').toDate(),
  }
}

function toUnix(date?: Date) {
  return date ? Math.floor(date.getTime() / 1000) : undefined
}

function formatTime(timestamp: number) {
  return timestamp ? dayjs.unix(timestamp).format('YYYY-MM-DD HH:mm:ss') : '-'
}

function parseUserIdsInput(raw: string): number[] {
  const seen = new Set<number>()
  const out: number[] = []
  for (const part of raw.split(/[\s,，]+/)) {
    const id = Number(part.trim())
    if (Number.isInteger(id) && id > 0 && !seen.has(id)) {
      seen.add(id)
      out.push(id)
    }
  }
  return out
}

function normalizeKind(value: string): SessionRiskKind {
  if (value === 'session' || value === 'cache') return value
  return 'all'
}

function userBadgeVariant(
  disabled: boolean | undefined,
  isNew: boolean
): 'secondary' | 'destructive' | 'outline' {
  if (disabled) return 'secondary'
  if (isNew) return 'destructive'
  return 'outline'
}

export function SessionRiskPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [activeTab, setActiveTab] = useState<'shared' | 'passes'>('shared')
  const [kind, setKind] = useState<SessionRiskKind>('all')
  const [dateRange, setDateRange] = useState(defaultDateRange)
  const [includeDisabled, setIncludeDisabled] = useState(false)
  const [includePassed, setIncludePassed] = useState(false)
  const [page, setPage] = useState(1)
  const [keywordInput, setKeywordInput] = useState('')
  const [keyword, setKeyword] = useState('')

  const [passPage, setPassPage] = useState(1)
  const [passKeywordInput, setPassKeywordInput] = useState('')
  const [passKeyword, setPassKeyword] = useState('')

  const [selectedItem, setSelectedItem] = useState<SessionRiskItem | null>(null)
  const [selectedUserIds, setSelectedUserIds] = useState<number[]>([])
  const [banReason, setBanReason] = useState('')
  const [banDuration, setBanDuration] = useState(0)

  const [passDialogOpen, setPassDialogOpen] = useState(false)
  const [passIdentifierReadOnly, setPassIdentifierReadOnly] = useState(false)
  const [passIdentifier, setPassIdentifier] = useState('')
  const [passKind, setPassKind] = useState<SessionRiskKind>('all')
  const [passNote, setPassNote] = useState('')
  const [passRetrigger, setPassRetrigger] = useState(false)
  const [passUserIdsText, setPassUserIdsText] = useState('')

  const [revokeTarget, setRevokeTarget] = useState<SessionRiskPassInfo | null>(
    null
  )

  const configQuery = useQuery({
    queryKey: ['risk', 'session', 'config'],
    queryFn: async () => {
      const response = await getSessionRiskConfig()
      if (!response.success) {
        throw new Error(response.message || t('Failed to load data'))
      }
      return response.data
    },
  })

  const recordingMutation = useMutation({
    mutationFn: async (enabled: boolean) => {
      const response = await updateSessionRiskRecording(enabled)
      if (!response.success) {
        throw new Error(response.message || t('Failed to save settings'))
      }
      return response.data
    },
    onSuccess: async () => {
      toast.success(t('Settings saved'))
      await queryClient.invalidateQueries({
        queryKey: ['risk', 'session', 'config'],
      })
    },
    onError: (mutationError: Error) => toast.error(mutationError.message),
  })

  const start = toUnix(dateRange.start)
  const end = toUnix(dateRange.end)
  const { data, error, isLoading } = useQuery({
    queryKey: [
      'risk',
      'session',
      'shared',
      kind,
      start,
      end,
      page,
      keyword,
      includeDisabled,
      includePassed,
    ],
    queryFn: async () => {
      const response = await getSharedSessions({
        kind,
        p: page,
        page_size: PAGE_SIZE,
        keyword,
        start_timestamp: start,
        end_timestamp: end,
        include_disabled: includeDisabled,
        include_passed: includePassed,
      })
      if (!response.success) {
        throw new Error(response.message || t('Failed to load data'))
      }
      return response.data
    },
    refetchInterval: 60000,
  })

  const passesQuery = useQuery({
    queryKey: ['risk', 'session', 'passes', passPage, passKeyword],
    queryFn: async () => {
      const response = await getSessionRiskPasses({
        p: passPage,
        page_size: PAGE_SIZE,
        keyword: passKeyword,
      })
      if (!response.success) {
        throw new Error(response.message || t('Failed to load data'))
      }
      return response.data
    },
  })

  const invalidateRiskQueries = async () => {
    await queryClient.invalidateQueries({
      queryKey: ['risk', 'session', 'shared'],
    })
    await queryClient.invalidateQueries({
      queryKey: ['risk', 'session', 'passes'],
    })
    await queryClient.invalidateQueries({
      queryKey: ['risk', 'multi-account'],
    })
  }

  const banMutation = useMutation({
    mutationFn: async () => {
      if (!selectedItem || !data) throw new Error(t('No data'))
      const response = await banSharedSessionUsers({
        kind,
        identifier: selectedItem.identifier,
        start: data.start,
        end: data.end,
        user_ids: selectedUserIds,
        reason: banReason.trim(),
        duration_minutes: banDuration,
      })
      if (!response.success) {
        throw new Error(response.message || t('Ban failed'))
      }
      return response.data
    },
    onSuccess: async (result) => {
      const failures = result?.failures ?? []
      if (failures.length > 0) {
        toast.warning(
          t('Ban completed with failures', {
            success: result?.success ?? 0,
            failed: failures.length,
          })
        )
      } else {
        toast.success(t('Account banned successfully'))
      }
      setSelectedItem(null)
      setSelectedUserIds([])
      await invalidateRiskQueries()
      await queryClient.invalidateQueries({ queryKey: ['risk', 'ban-logs'] })
    },
    onError: (mutationError: Error) => toast.error(mutationError.message),
  })

  const passMutation = useMutation({
    mutationFn: async () => {
      const identifier = passIdentifier.trim()
      if (!identifier) {
        throw new Error(t('Enter session ID or cache key'))
      }
      const response = await passSharedSession({
        identifier,
        kind: passKind,
        note: passNote.trim(),
        retrigger_on_new_user: passRetrigger,
        user_ids: parseUserIdsInput(passUserIdsText),
      })
      if (!response.success) {
        throw new Error(response.message || t('Operation failed'))
      }
      return response.data
    },
    onSuccess: async () => {
      toast.success(t('Identifier passed'))
      setPassDialogOpen(false)
      await invalidateRiskQueries()
    },
    onError: (mutationError: Error) => toast.error(mutationError.message),
  })

  const revokeMutation = useMutation({
    mutationFn: async (id: number) => {
      const response = await deleteSessionRiskPass(id)
      if (!response.success) {
        throw new Error(response.message || t('Operation failed'))
      }
    },
    onSuccess: async () => {
      toast.success(t('Pass revoked'))
      setRevokeTarget(null)
      await invalidateRiskQueries()
    },
    onError: (mutationError: Error) => toast.error(mutationError.message),
  })

  const applySearch = () => {
    setKeyword(keywordInput.trim())
    setPage(1)
  }

  const applyPassSearch = () => {
    setPassKeyword(passKeywordInput.trim())
    setPassPage(1)
  }

  const filterKindLabel = (value: SessionRiskKind) => {
    if (value === 'all') return t('All')
    if (value === 'cache') return t('Cache Key')
    return t('Session ID')
  }

  const itemKindLabel = (value: string) => {
    if (value === 'cache') return t('Cache Key')
    if (value === 'session') return t('Session ID')
    return t('Session + Cache')
  }

  const openReviewDialog = (item: SessionRiskItem) => {
    setSelectedItem(item)
    const enabledUserIds = item.users
      .filter((user) => !user.disabled)
      .map((user) => user.user_id)
    const defaultIds =
      item.pass_info?.retrigger_on_new_user && item.new_user_ids?.length
        ? item.new_user_ids.filter((id) => enabledUserIds.includes(id))
        : enabledUserIds
    setSelectedUserIds(defaultIds)
    if (item.kind === 'session') {
      setBanReason(t('Administrator confirmed shared session ID abuse'))
    } else if (item.kind === 'cache') {
      setBanReason(t('Administrator confirmed shared cache key abuse'))
    } else {
      setBanReason(t('Administrator confirmed shared identifier abuse'))
    }
    setBanDuration(0)
  }

  const openPassDialogFromItem = (item: SessionRiskItem) => {
    const enabledIds = item.users
      .filter((user) => !user.disabled)
      .map((user) => user.user_id)
    setPassIdentifierReadOnly(true)
    setPassIdentifier(item.identifier)
    setPassKind(normalizeKind(item.kind))
    setPassNote(item.pass_info?.note ?? '')
    setPassRetrigger(item.pass_info?.retrigger_on_new_user ?? false)
    setPassUserIdsText(enabledIds.join(', '))
    setPassDialogOpen(true)
  }

  const openManualPassDialog = () => {
    setPassIdentifierReadOnly(false)
    setPassIdentifier('')
    setPassKind('all')
    setPassNote('')
    setPassRetrigger(false)
    setPassUserIdsText('')
    setPassDialogOpen(true)
  }

  const toggleUser = (userId: number, checked: boolean) => {
    setSelectedUserIds((current) =>
      checked
        ? [...new Set([...current, userId])]
        : current.filter((id) => id !== userId)
    )
  }

  const totalPages = data ? Math.max(1, Math.ceil(data.total / PAGE_SIZE)) : 1
  const passTotalPages = passesQuery.data
    ? Math.max(1, Math.ceil(passesQuery.data.total / PAGE_SIZE))
    : 1

  const renderPassBadge = (item: SessionRiskItem) => {
    if (item.new_user_ids && item.new_user_ids.length > 0) {
      return (
        <Badge variant='destructive'>
          {t('New Accounts')}: {item.new_user_ids.length}
        </Badge>
      )
    }
    if (item.pass_info) {
      return <Badge variant='outline'>{t('Passed')}</Badge>
    }
    return null
  }

  const renderSharedTableBody = () => {
    if (isLoading) {
      return (
        <tr>
          <td
            colSpan={6}
            className='text-muted-foreground px-4 py-10 text-center'
          >
            {t('Loading...')}
          </td>
        </tr>
      )
    }
    if (!data?.items.length) {
      return (
        <tr>
          <td
            colSpan={6}
            className='text-muted-foreground px-4 py-10 text-center'
          >
            {t('No data')}
          </td>
        </tr>
      )
    }
    return data.items.map((item) => {
      const newSet = new Set(item.new_user_ids ?? [])
      return (
        <tr
          key={`${item.kind}:${item.identifier}`}
          className='hover:bg-muted/30'
        >
          <td className='px-4 py-3'>
            <div className='flex flex-wrap items-center gap-1.5'>
              <Badge variant='secondary'>{itemKindLabel(item.kind)}</Badge>
              {renderPassBadge(item)}
            </div>
            <div className='mt-1 font-mono text-xs break-all'>
              {item.identifier}
            </div>
            <div className='text-muted-foreground mt-1 flex flex-wrap gap-1'>
              {item.sources.map((source) => (
                <Badge key={source} variant='outline'>
                  {source}
                </Badge>
              ))}
            </div>
          </td>
          <td className='px-4 py-3'>
            <div className='flex flex-wrap gap-1.5'>
              {item.users.map((user) => (
                <Badge
                  key={user.user_id}
                  variant={userBadgeVariant(
                    user.disabled,
                    newSet.has(user.user_id)
                  )}
                  className='h-auto max-w-full whitespace-normal'
                >
                  #{user.user_id} {user.username}
                  {user.disabled ? ` (${t('Disabled')})` : ''}
                  {!user.disabled && newSet.has(user.user_id)
                    ? ` (${t('New')})`
                    : ''}
                </Badge>
              ))}
            </div>
          </td>
          <td className='px-4 py-3'>{item.request_count}</td>
          <td className='px-4 py-3'>{item.error_count}</td>
          <td className='px-4 py-3'>{formatTime(item.last_seen_at)}</td>
          <td className='px-4 py-3 text-right'>
            <div className='flex justify-end gap-2'>
              <Button
                variant='outline'
                size='sm'
                onClick={() => openPassDialogFromItem(item)}
              >
                <CheckCircle2 data-icon='inline-start' className='size-4' />
                {t('Pass')}
              </Button>
              <Button
                variant='outline'
                size='sm'
                onClick={() => openReviewDialog(item)}
              >
                <Eye data-icon='inline-start' className='size-4' />
                {t('Review')}
              </Button>
            </div>
          </td>
        </tr>
      )
    })
  }

  const renderItemCards = () => (
    <div className='grid gap-3 sm:hidden'>
      {isLoading && (
        <div className='border-border text-muted-foreground rounded-lg border px-4 py-10 text-center text-sm'>
          {t('Loading...')}
        </div>
      )}
      {!isLoading && !data?.items.length && (
        <div className='border-border text-muted-foreground rounded-lg border px-4 py-10 text-center text-sm'>
          {t('No data')}
        </div>
      )}
      {!isLoading &&
        data?.items.map((item) => {
          const newSet = new Set(item.new_user_ids ?? [])
          return (
            <Card key={`${item.kind}:${item.identifier}`} className='min-w-0'>
              <CardHeader className='gap-3 pb-3'>
                <div className='flex min-w-0 items-start justify-between gap-3'>
                  <div className='min-w-0'>
                    <div className='flex flex-wrap items-center gap-1.5'>
                      <Badge variant='secondary'>
                        {itemKindLabel(item.kind)}
                      </Badge>
                      {renderPassBadge(item)}
                    </div>
                    <CardTitle className='mt-1 font-mono text-sm break-all'>
                      {item.identifier}
                    </CardTitle>
                  </div>
                  <Badge variant='destructive'>
                    {t('Users')}: {item.user_count}
                  </Badge>
                </div>
              </CardHeader>
              <CardContent className='min-w-0 space-y-3 text-sm'>
                <div className='flex flex-wrap gap-1.5'>
                  {item.users.map((user) => (
                    <Badge
                      key={user.user_id}
                      variant={userBadgeVariant(
                        user.disabled,
                        newSet.has(user.user_id)
                      )}
                      className='h-auto max-w-full whitespace-normal'
                    >
                      #{user.user_id} {user.username}
                      {user.disabled ? ` (${t('Disabled')})` : ''}
                      {!user.disabled && newSet.has(user.user_id)
                        ? ` (${t('New')})`
                        : ''}
                    </Badge>
                  ))}
                </div>
                <div className='text-muted-foreground flex items-center justify-between'>
                  <span>{t('Requests')}</span>
                  <span>
                    {item.request_count} ({t('Errors')}: {item.error_count})
                  </span>
                </div>
                <div className='text-muted-foreground flex items-center justify-between'>
                  <span>{t('Last Seen')}</span>
                  <span>{formatTime(item.last_seen_at)}</span>
                </div>
                <div className='grid grid-cols-2 gap-2'>
                  <Button
                    variant='outline'
                    className='w-full'
                    onClick={() => openPassDialogFromItem(item)}
                  >
                    <CheckCircle2 data-icon='inline-start' className='size-4' />
                    {t('Pass')}
                  </Button>
                  <Button
                    variant='outline'
                    className='w-full'
                    onClick={() => openReviewDialog(item)}
                  >
                    <Eye data-icon='inline-start' className='size-4' />
                    {t('Review')}
                  </Button>
                </div>
              </CardContent>
            </Card>
          )
        })}
    </div>
  )

  const renderPassesTableBody = () => {
    if (passesQuery.isLoading) {
      return (
        <tr>
          <td
            colSpan={6}
            className='text-muted-foreground px-4 py-10 text-center'
          >
            {t('Loading...')}
          </td>
        </tr>
      )
    }
    if (!passesQuery.data?.items.length) {
      return (
        <tr>
          <td
            colSpan={6}
            className='text-muted-foreground px-4 py-10 text-center'
          >
            {t('No data')}
          </td>
        </tr>
      )
    }
    return passesQuery.data.items.map((record) => (
      <tr key={record.id} className='hover:bg-muted/30'>
        <td className='px-4 py-3'>
          <Badge variant='secondary'>{itemKindLabel(record.kind)}</Badge>
          <div className='mt-1 font-mono text-xs break-all'>
            {record.identifier}
          </div>
        </td>
        <td className='px-4 py-3'>
          <Badge variant={record.retrigger_on_new_user ? 'outline' : 'default'}>
            {record.retrigger_on_new_user
              ? t('Retrigger on New User')
              : t('Whole Key')}
          </Badge>
          {record.approved_user_ids.length > 0 && (
            <div className='text-muted-foreground mt-1 text-xs'>
              {t('Approved Accounts')}:{' '}
              {record.approved_user_ids.map((id) => `#${id}`).join(', ')}
            </div>
          )}
        </td>
        <td className='px-4 py-3 text-sm break-words'>{record.note || '-'}</td>
        <td className='px-4 py-3 text-sm'>
          {record.operator_username
            ? `#${record.operator_id} ${record.operator_username}`
            : `#${record.operator_id}`}
        </td>
        <td className='px-4 py-3 text-sm'>{formatTime(record.updated_at)}</td>
        <td className='px-4 py-3 text-right'>
          <Button
            variant='outline'
            size='sm'
            onClick={() => setRevokeTarget(record)}
          >
            <RotateCcw data-icon='inline-start' className='size-4' />
            {t('Revoke')}
          </Button>
        </td>
      </tr>
    ))
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Session Risk')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='min-w-0 space-y-6'>
          {error && (
            <div className='border-destructive/40 bg-destructive/10 text-destructive rounded-lg border px-4 py-3 text-sm'>
              {error.message}
            </div>
          )}

          <Card className='min-w-0'>
            <CardHeader className='pb-2'>
              <CardTitle className='text-sm font-medium'>
                {t('Record Session Identifiers')}
              </CardTitle>
            </CardHeader>
            <CardContent className='space-y-3'>
              <div className='flex items-center gap-3'>
                <Switch
                  checked={configQuery.data?.session_recording_enabled ?? false}
                  disabled={
                    configQuery.isLoading || recordingMutation.isPending
                  }
                  onCheckedChange={(checked) =>
                    recordingMutation.mutate(checked)
                  }
                />
                <span className='text-sm'>
                  {configQuery.data?.session_recording_enabled
                    ? t('Recording enabled')
                    : t('Recording disabled')}
                </span>
              </div>
              <p className='text-muted-foreground text-sm'>
                {t(
                  'When enabled, session IDs and cache affinity identifiers from original client requests are recorded in logs for shared-session risk analysis. Existing logs are not backfilled.'
                )}
              </p>
            </CardContent>
          </Card>

          <Tabs
            value={activeTab}
            onValueChange={(value) =>
              setActiveTab(value === 'passes' ? 'passes' : 'shared')
            }
          >
            <TabsList>
              <TabsTrigger value='shared'>
                {t('Shared Identifiers')}
              </TabsTrigger>
              <TabsTrigger value='passes'>
                {t('Passed Identifiers')}
                {passesQuery.data && passesQuery.data.total > 0
                  ? ` (${passesQuery.data.total})`
                  : ''}
              </TabsTrigger>
            </TabsList>

            <TabsContent value='shared' className='mt-4 space-y-4'>
              <div className='flex flex-col gap-3 lg:flex-row lg:flex-wrap lg:items-center'>
                <div className='flex flex-wrap gap-2'>
                  {(['all', 'session', 'cache'] as const).map((value) => (
                    <Button
                      key={value}
                      variant={kind === value ? 'default' : 'outline'}
                      size='sm'
                      onClick={() => {
                        setKind(value)
                        setPage(1)
                      }}
                    >
                      {filterKindLabel(value)}
                    </Button>
                  ))}
                </div>
                <CompactDateTimeRangePicker
                  className='lg:w-auto'
                  start={dateRange.start}
                  end={dateRange.end}
                  onChange={(range) => {
                    setDateRange(range)
                    setPage(1)
                  }}
                />
                <div className='relative w-full max-w-md'>
                  <Search className='text-muted-foreground absolute top-1/2 left-3 size-4 -translate-y-1/2' />
                  <Input
                    className='pl-9'
                    value={keywordInput}
                    onChange={(event) => setKeywordInput(event.target.value)}
                    onKeyDown={(event) =>
                      event.key === 'Enter' && applySearch()
                    }
                    placeholder={t('Search identifier, account, token, or IP')}
                  />
                </div>
                <Button className='w-full sm:w-auto' onClick={applySearch}>
                  <Search data-icon='inline-start' className='size-4' />
                  {t('Search')}
                </Button>
              </div>

              <div className='flex flex-wrap items-center gap-6'>
                <label className='flex cursor-pointer items-center gap-2 text-sm'>
                  <Checkbox
                    checked={includeDisabled}
                    onCheckedChange={(checked) => {
                      setIncludeDisabled(checked === true)
                      setPage(1)
                    }}
                  />
                  <span>{t('Include disabled accounts')}</span>
                </label>
                <label className='flex cursor-pointer items-center gap-2 text-sm'>
                  <Checkbox
                    checked={includePassed}
                    onCheckedChange={(checked) => {
                      setIncludePassed(checked === true)
                      setPage(1)
                    }}
                  />
                  <span>{t('Include passed identifiers')}</span>
                </label>
              </div>

              {renderItemCards()}

              <div className='border-border hidden max-w-full overflow-x-auto rounded-lg border sm:block'>
                <table className='divide-border min-w-[68rem] table-fixed divide-y text-sm'>
                  <thead className='bg-muted/50'>
                    <tr>
                      <th className='text-muted-foreground min-w-64 px-4 py-3 text-left font-medium'>
                        {kind === 'all'
                          ? t('Identifier')
                          : filterKindLabel(kind)}
                      </th>
                      <th className='text-muted-foreground min-w-56 px-4 py-3 text-left font-medium'>
                        {t('Related Accounts')}
                      </th>
                      <th className='text-muted-foreground w-24 px-4 py-3 text-left font-medium'>
                        {t('Requests')}
                      </th>
                      <th className='text-muted-foreground w-24 px-4 py-3 text-left font-medium'>
                        {t('Errors')}
                      </th>
                      <th className='text-muted-foreground w-44 px-4 py-3 text-left font-medium'>
                        {t('Last Seen')}
                      </th>
                      <th className='text-muted-foreground w-48 px-4 py-3 text-right font-medium'>
                        {t('Actions')}
                      </th>
                    </tr>
                  </thead>
                  <tbody className='divide-border divide-y'>
                    {renderSharedTableBody()}
                  </tbody>
                </table>
              </div>

              {data && data.total > 0 && (
                <div className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
                  <span className='text-muted-foreground text-sm'>
                    {t('Total')}: {data.total}
                  </span>
                  <div className='flex w-full items-center justify-between gap-2 sm:w-auto sm:justify-end'>
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={page <= 1}
                      onClick={() =>
                        setPage((current) => Math.max(1, current - 1))
                      }
                    >
                      {t('Prev')}
                    </Button>
                    <span className='text-muted-foreground px-2 text-sm'>
                      {page} / {totalPages}
                    </span>
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={page >= totalPages}
                      onClick={() => setPage((current) => current + 1)}
                    >
                      {t('Next')}
                    </Button>
                  </div>
                </div>
              )}
            </TabsContent>

            <TabsContent value='passes' className='mt-4 space-y-4'>
              {passesQuery.error && (
                <div className='border-destructive/40 bg-destructive/10 text-destructive rounded-lg border px-4 py-3 text-sm'>
                  {passesQuery.error.message}
                </div>
              )}

              <div className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
                <div className='flex flex-1 flex-col gap-2 sm:flex-row sm:items-center'>
                  <div className='relative w-full max-w-md'>
                    <Search className='text-muted-foreground absolute top-1/2 left-3 size-4 -translate-y-1/2' />
                    <Input
                      className='pl-9'
                      value={passKeywordInput}
                      onChange={(event) =>
                        setPassKeywordInput(event.target.value)
                      }
                      onKeyDown={(event) =>
                        event.key === 'Enter' && applyPassSearch()
                      }
                      placeholder={t('Search identifier or note')}
                    />
                  </div>
                  <Button
                    variant='outline'
                    className='w-full sm:w-auto'
                    onClick={applyPassSearch}
                  >
                    <Search data-icon='inline-start' className='size-4' />
                    {t('Search')}
                  </Button>
                </div>
                <Button
                  className='w-full sm:w-auto'
                  onClick={openManualPassDialog}
                >
                  <Plus data-icon='inline-start' className='size-4' />
                  {t('Add Passed Identifier')}
                </Button>
              </div>

              <div className='grid gap-3 sm:hidden'>
                {passesQuery.isLoading && (
                  <div className='border-border text-muted-foreground rounded-lg border px-4 py-10 text-center text-sm'>
                    {t('Loading...')}
                  </div>
                )}
                {!passesQuery.isLoading && !passesQuery.data?.items.length && (
                  <div className='border-border text-muted-foreground rounded-lg border px-4 py-10 text-center text-sm'>
                    {t('No data')}
                  </div>
                )}
                {!passesQuery.isLoading &&
                  passesQuery.data?.items.map((record) => (
                    <Card key={record.id} className='min-w-0'>
                      <CardHeader className='gap-2 pb-2'>
                        <div className='flex flex-wrap items-center gap-1.5'>
                          <Badge variant='secondary'>
                            {itemKindLabel(record.kind)}
                          </Badge>
                          <Badge
                            variant={
                              record.retrigger_on_new_user
                                ? 'outline'
                                : 'default'
                            }
                          >
                            {record.retrigger_on_new_user
                              ? t('Retrigger on New User')
                              : t('Whole Key')}
                          </Badge>
                        </div>
                        <CardTitle className='font-mono text-sm break-all'>
                          {record.identifier}
                        </CardTitle>
                      </CardHeader>
                      <CardContent className='space-y-2 text-sm'>
                        {record.note && (
                          <p className='break-words'>{record.note}</p>
                        )}
                        <div className='text-muted-foreground flex items-center justify-between text-xs'>
                          <span>{t('Operator')}</span>
                          <span>
                            {record.operator_username
                              ? `#${record.operator_id} ${record.operator_username}`
                              : `#${record.operator_id}`}
                          </span>
                        </div>
                        <div className='text-muted-foreground flex items-center justify-between text-xs'>
                          <span>{t('Updated At')}</span>
                          <span>{formatTime(record.updated_at)}</span>
                        </div>
                        <Button
                          variant='outline'
                          className='w-full'
                          onClick={() => setRevokeTarget(record)}
                        >
                          <RotateCcw
                            data-icon='inline-start'
                            className='size-4'
                          />
                          {t('Revoke')}
                        </Button>
                      </CardContent>
                    </Card>
                  ))}
              </div>

              <div className='border-border hidden max-w-full overflow-x-auto rounded-lg border sm:block'>
                <table className='divide-border min-w-[64rem] table-fixed divide-y text-sm'>
                  <thead className='bg-muted/50'>
                    <tr>
                      <th className='text-muted-foreground min-w-64 px-4 py-3 text-left font-medium'>
                        {t('Identifier')}
                      </th>
                      <th className='text-muted-foreground w-56 px-4 py-3 text-left font-medium'>
                        {t('Pass Policy')}
                      </th>
                      <th className='text-muted-foreground min-w-48 px-4 py-3 text-left font-medium'>
                        {t('Note')}
                      </th>
                      <th className='text-muted-foreground w-40 px-4 py-3 text-left font-medium'>
                        {t('Operator')}
                      </th>
                      <th className='text-muted-foreground w-44 px-4 py-3 text-left font-medium'>
                        {t('Updated At')}
                      </th>
                      <th className='text-muted-foreground w-28 px-4 py-3 text-right font-medium'>
                        {t('Actions')}
                      </th>
                    </tr>
                  </thead>
                  <tbody className='divide-border divide-y'>
                    {renderPassesTableBody()}
                  </tbody>
                </table>
              </div>

              {passesQuery.data && passesQuery.data.total > 0 && (
                <div className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
                  <span className='text-muted-foreground text-sm'>
                    {t('Total')}: {passesQuery.data.total}
                  </span>
                  <div className='flex w-full items-center justify-between gap-2 sm:w-auto sm:justify-end'>
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={passPage <= 1}
                      onClick={() =>
                        setPassPage((current) => Math.max(1, current - 1))
                      }
                    >
                      {t('Prev')}
                    </Button>
                    <span className='text-muted-foreground px-2 text-sm'>
                      {passPage} / {passTotalPages}
                    </span>
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={passPage >= passTotalPages}
                      onClick={() => setPassPage((current) => current + 1)}
                    >
                      {t('Next')}
                    </Button>
                  </div>
                </div>
              )}
            </TabsContent>
          </Tabs>
        </div>

        <Dialog
          open={selectedItem !== null}
          onOpenChange={(open) => {
            if (!open && !banMutation.isPending) setSelectedItem(null)
          }}
        >
          <DialogContent className='max-h-[90vh] overflow-x-hidden overflow-y-auto sm:max-w-4xl'>
            <DialogHeader>
              <DialogTitle className='flex min-w-0 items-start gap-2 pr-8'>
                <Fingerprint className='size-5 shrink-0' />
                <span className='min-w-0 break-words'>
                  {t('Shared Identifier Review')}
                </span>
              </DialogTitle>
              <DialogDescription className='break-words'>
                {selectedItem && (
                  <span className='flex flex-wrap items-center gap-2'>
                    <Badge variant='secondary'>
                      {itemKindLabel(selectedItem.kind)}
                    </Badge>
                    <Badge variant='destructive'>
                      {t('Users')}: {selectedItem.user_count}
                    </Badge>
                    <span className='font-mono text-xs break-all'>
                      {selectedItem.identifier}
                    </span>
                  </span>
                )}
              </DialogDescription>
            </DialogHeader>

            {selectedItem && (
              <div className='min-w-0 space-y-6'>
                {selectedItem.pass_info && (
                  <div className='border-border bg-muted/40 rounded-lg border px-4 py-3 text-sm'>
                    {selectedItem.new_user_ids &&
                    selectedItem.new_user_ids.length > 0
                      ? t(
                          'New accounts appeared outside the approved list. You can ban the new accounts or update the pass.'
                        )
                      : t(
                          'This identifier is currently passed. Revoke the pass before banning protected accounts.'
                        )}
                    {selectedItem.pass_info.note && (
                      <div className='text-muted-foreground mt-1 text-xs'>
                        {t('Note')}: {selectedItem.pass_info.note}
                      </div>
                    )}
                  </div>
                )}

                <section className='space-y-3'>
                  <h3 className='font-medium'>{t('Related Accounts')}</h3>
                  <div className='space-y-2'>
                    {selectedItem.users.map((user) => {
                      const isNew = (selectedItem.new_user_ids ?? []).includes(
                        user.user_id
                      )
                      return (
                        <label
                          key={user.user_id}
                          className='border-border flex min-w-0 items-center gap-3 rounded-lg border p-3'
                        >
                          <Checkbox
                            disabled={user.disabled}
                            checked={
                              !user.disabled &&
                              selectedUserIds.includes(user.user_id)
                            }
                            onCheckedChange={(checked) =>
                              toggleUser(user.user_id, checked === true)
                            }
                          />
                          <span className='min-w-0 flex-1 font-medium break-all'>
                            #{user.user_id} {user.username}
                          </span>
                          {user.disabled && (
                            <Badge variant='secondary'>{t('Disabled')}</Badge>
                          )}
                          {!user.disabled && isNew && (
                            <Badge variant='destructive'>{t('New')}</Badge>
                          )}
                          <span className='text-muted-foreground shrink-0 text-sm'>
                            {t('Requests')}: {user.request_count}
                          </span>
                        </label>
                      )
                    })}
                  </div>
                </section>

                <section className='space-y-3'>
                  <h3 className='font-medium'>{t('Related Tokens')}</h3>
                  <div className='flex flex-wrap gap-1.5'>
                    {selectedItem.tokens.map((token) => (
                      <Badge
                        key={token.token_id}
                        variant='outline'
                        className='h-auto max-w-full whitespace-normal'
                      >
                        #{token.token_id} {token.token_name} ({token.username})
                      </Badge>
                    ))}
                  </div>
                </section>

                <section className='grid gap-x-6 gap-y-3 md:grid-cols-2'>
                  <div>
                    <div className='text-muted-foreground text-xs font-medium'>
                      {t('IP Addresses')}
                    </div>
                    <div className='mt-1 font-mono text-xs break-all'>
                      {selectedItem.ips.length
                        ? selectedItem.ips.join(', ')
                        : '-'}
                    </div>
                  </div>
                  <div>
                    <div className='text-muted-foreground text-xs font-medium'>
                      {t('Observed At')}
                    </div>
                    <div className='mt-1'>
                      {formatTime(selectedItem.first_seen_at)} -{' '}
                      {formatTime(selectedItem.last_seen_at)}
                    </div>
                  </div>
                </section>

                <section className='grid gap-4'>
                  <div className='grid gap-2'>
                    <Label htmlFor='session-risk-ban-reason'>
                      {t('Ban Reason')}
                    </Label>
                    <Input
                      id='session-risk-ban-reason'
                      value={banReason}
                      maxLength={5000}
                      onChange={(event) => setBanReason(event.target.value)}
                    />
                  </div>
                  <div className='grid gap-2'>
                    <Label htmlFor='session-risk-ban-duration'>
                      {t('Ban Duration')}
                    </Label>
                    <select
                      id='session-risk-ban-duration'
                      className='border-input bg-background h-9 w-full rounded-lg border px-3 text-sm shadow-xs'
                      value={banDuration}
                      onChange={(event) =>
                        setBanDuration(Number(event.target.value))
                      }
                    >
                      <option value={0}>{t('Permanent Ban')}</option>
                      <option value={1440}>{t('1 Day')}</option>
                      <option value={10080}>{t('7 Days')}</option>
                      <option value={43200}>{t('30 Days')}</option>
                    </select>
                  </div>
                </section>

                <DialogFooter>
                  <Button
                    variant='outline'
                    className='w-full sm:w-auto'
                    disabled={banMutation.isPending}
                    onClick={() => setSelectedItem(null)}
                  >
                    {t('Cancel')}
                  </Button>
                  <Button
                    variant='outline'
                    className='w-full sm:w-auto'
                    disabled={banMutation.isPending}
                    onClick={() => {
                      const item = selectedItem
                      setSelectedItem(null)
                      openPassDialogFromItem(item)
                    }}
                  >
                    <CheckCircle2 data-icon='inline-start' className='size-4' />
                    {t('Pass Identifier')}
                  </Button>
                  <Button
                    variant='destructive'
                    className='w-full sm:w-auto'
                    disabled={
                      selectedUserIds.length === 0 ||
                      !banReason.trim() ||
                      banMutation.isPending
                    }
                    onClick={() => banMutation.mutate()}
                  >
                    <Ban data-icon='inline-start' className='size-4' />
                    {banMutation.isPending
                      ? t('Processing...')
                      : t('Ban Selected Users', {
                          count: selectedUserIds.length,
                        })}
                  </Button>
                </DialogFooter>
              </div>
            )}
          </DialogContent>
        </Dialog>

        <Dialog
          open={passDialogOpen}
          onOpenChange={(open) => {
            if (!open && !passMutation.isPending) setPassDialogOpen(false)
          }}
        >
          <DialogContent className='sm:max-w-xl'>
            <DialogHeader>
              <DialogTitle>
                {passIdentifierReadOnly
                  ? t('Pass Identifier')
                  : t('Add Passed Identifier')}
              </DialogTitle>
            </DialogHeader>
            <div className='grid gap-4'>
              <div className='grid gap-2'>
                <Label htmlFor='session-risk-pass-identifier'>
                  {t('Identifier')}
                </Label>
                <Input
                  id='session-risk-pass-identifier'
                  value={passIdentifier}
                  readOnly={passIdentifierReadOnly}
                  onChange={(event) => setPassIdentifier(event.target.value)}
                  placeholder={t('Enter session ID or cache key')}
                />
              </div>
              <div className='grid gap-2'>
                <Label htmlFor='session-risk-pass-kind'>
                  {t('Identifier Type')}
                </Label>
                <select
                  id='session-risk-pass-kind'
                  className='border-input bg-background h-9 w-full rounded-lg border px-3 text-sm shadow-xs'
                  value={passKind}
                  onChange={(event) =>
                    setPassKind(normalizeKind(event.target.value))
                  }
                >
                  <option value='all'>{t('Session + Cache')}</option>
                  <option value='session'>{t('Session ID')}</option>
                  <option value='cache'>{t('Cache Key')}</option>
                </select>
              </div>
              <label className='flex cursor-pointer items-center gap-2 text-sm'>
                <Checkbox
                  checked={passRetrigger}
                  onCheckedChange={(checked) =>
                    setPassRetrigger(checked === true)
                  }
                />
                <span>{t('Retrigger when new accounts appear')}</span>
              </label>
              {passRetrigger && (
                <div className='grid gap-2'>
                  <Label htmlFor='session-risk-pass-users'>
                    {t('Approved Accounts')}
                  </Label>
                  <Input
                    id='session-risk-pass-users'
                    value={passUserIdsText}
                    onChange={(event) => setPassUserIdsText(event.target.value)}
                    placeholder={t(
                      'Approved user IDs (optional, comma-separated)'
                    )}
                  />
                </div>
              )}
              <div className='grid gap-2'>
                <Label htmlFor='session-risk-pass-note'>{t('Note')}</Label>
                <Textarea
                  id='session-risk-pass-note'
                  value={passNote}
                  maxLength={1000}
                  onChange={(event) => setPassNote(event.target.value)}
                  placeholder={t(
                    'Optional note explaining why this identifier is safe'
                  )}
                />
              </div>
            </div>
            <DialogFooter>
              <Button
                variant='outline'
                disabled={passMutation.isPending}
                onClick={() => setPassDialogOpen(false)}
              >
                {t('Cancel')}
              </Button>
              <Button
                disabled={!passIdentifier.trim() || passMutation.isPending}
                onClick={() => passMutation.mutate()}
              >
                {passMutation.isPending ? t('Processing...') : t('Confirm')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <Dialog
          open={revokeTarget !== null}
          onOpenChange={(open) => {
            if (!open && !revokeMutation.isPending) setRevokeTarget(null)
          }}
        >
          <DialogContent className='sm:max-w-md'>
            <DialogHeader>
              <DialogTitle>{t('Revoke Pass')}</DialogTitle>
              <DialogDescription>
                {t('Confirm revoking pass for this identifier?')}
              </DialogDescription>
            </DialogHeader>
            {revokeTarget && (
              <div className='bg-muted/50 rounded-md px-3 py-2 font-mono text-xs break-all'>
                {revokeTarget.identifier}
              </div>
            )}
            <DialogFooter>
              <Button
                variant='outline'
                disabled={revokeMutation.isPending}
                onClick={() => setRevokeTarget(null)}
              >
                {t('Cancel')}
              </Button>
              <Button
                variant='destructive'
                disabled={!revokeTarget || revokeMutation.isPending}
                onClick={() => {
                  if (revokeTarget) revokeMutation.mutate(revokeTarget.id)
                }}
              >
                {revokeMutation.isPending ? t('Processing...') : t('Revoke')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
