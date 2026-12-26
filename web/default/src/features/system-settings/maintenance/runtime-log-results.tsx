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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Empty, EmptyDescription } from '@/components/ui/empty'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import dayjs from '@/lib/dayjs'

export type RuntimeLog = {
  event_id: string
  created_at: number
  level: string
  category: string
  instance_id: string
  request_id: string
  user_id: number
  token_id: number
  model_name: string
  group_name: string
  channel_id: number
  method: string
  path: string
  status_code: number
  duration_ms: number
  error_code: string
  message: string
  repeat_count: number
  first_seen_at: number
  last_seen_at: number
}

function formatTime(ms: number): string {
  return ms ? dayjs(ms).format('YYYY-MM-DD HH:mm:ss.SSS') : '—'
}

function LogDetails(props: { log: RuntimeLog; category: string }) {
  const { t } = useTranslation()
  const log = props.log
  const fields = [
    [t('Event ID'), log.event_id],
    [t('Time'), formatTime(log.created_at)],
    [t('Log level'), log.level],
    [t('Category'), props.category],
    [t('Instance ID'), log.instance_id],
    [t('Request ID'), log.request_id],
    [t('User ID'), log.user_id],
    [t('Token ID'), log.token_id],
    [t('Model Name'), log.model_name],
    [t('Group'), log.group_name],
    [t('Channel ID'), log.channel_id],
    [t('Request method'), log.method],
    [t('Path'), log.path],
    [t('Status Code'), log.status_code],
    [t('Duration (ms)'), log.duration_ms],
    [t('Error code'), log.error_code],
    [t('Repeat count'), log.repeat_count],
    [t('First seen'), formatTime(log.first_seen_at)],
    [t('Last Seen'), formatTime(log.last_seen_at)],
  ] as const

  return (
    <DialogContent className='max-h-[85dvh] grid-rows-[auto_minmax(0,1fr)] sm:max-w-2xl'>
      <DialogHeader>
        <DialogTitle>{t('Log Details')}</DialogTitle>
      </DialogHeader>
      <dl className='grid min-w-0 gap-3 overflow-auto pe-2 wrap-anywhere sm:grid-cols-2'>
        <div className='col-span-full'>
          <dt className='text-muted-foreground'>{t('Log message')}</dt>
          <dd className='font-mono whitespace-pre-wrap'>
            {log.message || '—'}
          </dd>
        </div>
        {fields.map(([label, value]) => (
          <div key={label}>
            <dt className='text-muted-foreground'>{label}</dt>
            <dd>{value === '' ? '—' : value}</dd>
          </div>
        ))}
      </dl>
    </DialogContent>
  )
}

export type LogPage = {
  items: RuntimeLog[]
  total: number
  page: number
  page_size: number
}

type ResultsProps = {
  data: LogPage
  categories: Record<string, string>
  loading: boolean
  onPage: (page: number, size: number) => void
}

export function RuntimeLogResults(props: ResultsProps) {
  const { t } = useTranslation()
  const [selected, setSelected] = useState<RuntimeLog | null>(null)
  const { items, total, page, page_size: size } = props.data
  const pages = Math.max(1, Math.ceil(total / size))
  const category = (log: RuntimeLog) =>
    props.categories[log.category] ?? log.category

  return (
    <>
      {items.length === 0 ? (
        <Empty>
          <EmptyDescription>{t('No data')}</EmptyDescription>
        </Empty>
      ) : (
        <div className='max-h-[50dvh] overflow-auto rounded-lg border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('Time')}</TableHead>
                <TableHead>{t('Log level')}</TableHead>
                <TableHead>{t('Category')}</TableHead>
                <TableHead>{t('Log message')}</TableHead>
                <TableHead>{t('Repeat count')}</TableHead>
                <TableHead>{t('Details')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((log) => (
                <TableRow key={log.event_id}>
                  <TableCell className='text-xs tabular-nums'>
                    {formatTime(log.created_at)}
                  </TableCell>
                  <TableCell>
                    <Badge
                      variant={
                        ['ERROR', 'FATAL'].includes(log.level)
                          ? 'destructive'
                          : 'secondary'
                      }
                    >
                      {log.level}
                    </Badge>
                  </TableCell>
                  <TableCell>{category(log)}</TableCell>
                  <TableCell className='max-w-xs truncate'>
                    {log.message || '—'}
                  </TableCell>
                  <TableCell>{log.repeat_count}</TableCell>
                  <TableCell>
                    <Button
                      size='sm'
                      variant='link'
                      onClick={() => setSelected(log)}
                    >
                      {t('Details')}
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
      <div className='flex flex-wrap items-center justify-between gap-3 text-sm'>
        <span>{t('Total {{total}} records', { total })}</span>
        <Label>
          {t('Rows per page')}
          <NativeSelect
            value={size}
            disabled={props.loading}
            onChange={(event) => props.onPage(1, Number(event.target.value))}
          >
            {[10, 20, 50, 100].map((n) => (
              <NativeSelectOption key={n} value={n}>
                {n}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Label>
        <div className='flex items-center gap-2'>
          <Button
            size='sm'
            variant='outline'
            disabled={props.loading || page <= 1}
            onClick={() => props.onPage(page - 1, size)}
          >
            {t('Previous page')}
          </Button>
          <span className='tabular-nums'>
            {page} / {pages}
          </span>
          <Button
            size='sm'
            variant='outline'
            disabled={props.loading || page >= pages}
            onClick={() => props.onPage(page + 1, size)}
          >
            {t('Next page')}
          </Button>
        </div>
      </div>
      <Dialog
        open={!!selected}
        onOpenChange={(open) => {
          if (!open) setSelected(null)
        }}
      >
        {selected && (
          <LogDetails log={selected} category={category(selected)} />
        )}
      </Dialog>
    </>
  )
}
