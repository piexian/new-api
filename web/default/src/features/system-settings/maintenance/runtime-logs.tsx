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
import { hashKey, keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'

import { type LogFilters, RuntimeLogFilters } from './runtime-log-filters'
import { type LogPage, RuntimeLogResults } from './runtime-log-results'

type RuntimeLogStatus = {
  mode: 'file' | 'database' | 'both'
  database_ready: boolean
  fallback: boolean
  queue_length: number
  queue_capacity: number
  write_failures: number
  dropped: number
  total: number
  instance_id: string
}

type RuntimeLogResponse = {
  success: boolean
  message: string
  data: LogPage & { status: RuntimeLogStatus }
}

type QueryParams = LogFilters & { page: number; page_size: number }

async function fetchRuntimeLogs(params: QueryParams) {
  const { data } = await api.get<RuntimeLogResponse>(
    '/api/performance/runtime-logs',
    { params, skipBusinessError: true, skipErrorHandler: true }
  )
  if (!data.success) throw new Error(data.message)
  return data.data
}

function LogStatus(props: { status: RuntimeLogStatus }) {
  const { t } = useTranslation()
  const status = props.status
  const modes = {
    file: t('File'),
    database: t('Database'),
    both: t('File and database'),
  }
  const fields = [
    [t('Mode'), modes[status.mode]],
    [t('Database ready'), status.database_ready ? t('Yes') : t('No')],
    [t('File fallback'), status.fallback ? t('Yes') : t('No')],
    [t('Write queue'), `${status.queue_length} / ${status.queue_capacity}`],
    [t('Write failures'), status.write_failures],
    [t('Dropped logs'), status.dropped],
    [t('Total'), status.total],
    [t('Instance ID'), status.instance_id || '—'],
  ] as const

  return (
    <dl className='grid grid-cols-2 gap-3 rounded-lg border p-4 text-sm md:grid-cols-4'>
      {fields.map(([label, value]) => (
        <div key={label}>
          <dt className='text-muted-foreground'>{label}</dt>
          <dd className='wrap-anywhere tabular-nums'>{value}</dd>
        </div>
      ))}
    </dl>
  )
}

export function RuntimeLogs() {
  const { t } = useTranslation()
  const [params, setParams] = useState<QueryParams>({ page: 1, page_size: 20 })
  const query = useQuery({
    queryKey: ['runtime-logs', params],
    queryFn: () => fetchRuntimeLogs(params),
    placeholderData: keepPreviousData,
    gcTime: 0,
    retry: false,
  })
  const status = query.data?.status
  const unavailable =
    status && (status.mode === 'file' || !status.database_ready)
  const categories = {
    system: t('System'),
    access: t('Access'),
    relay: t('Relay'),
    distributor: t('Distributor'),
    database: t('Database'),
    cache: t('Cache'),
    auth: t('Authentication'),
    channel: t('Channel'),
    task: t('Task'),
    recovery: t('Recovery'),
  }

  function search(filters: LogFilters) {
    const next = { ...filters, page: 1, page_size: params.page_size }
    if (hashKey([next]) === hashKey([params])) {
      void query.refetch()
    } else {
      setParams(next)
    }
  }

  return (
    <section className='min-w-0 space-y-3' aria-busy={query.isFetching}>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <h4 className='font-medium'>{t('Runtime logs')}</h4>
        <Button
          size='sm'
          variant='outline'
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          {query.isFetching ? t('Loading...') : t('Refresh')}
        </Button>
      </div>
      {query.isError && (
        <Alert variant='destructive'>
          <AlertDescription>
            {t('Failed to load runtime logs.')}
          </AlertDescription>
        </Alert>
      )}
      {status && <LogStatus status={status} />}
      {unavailable && (
        <Alert>
          <AlertDescription>
            {t(
              'To query runtime logs, enable database logging and make sure the database is available.'
            )}
          </AlertDescription>
        </Alert>
      )}
      <details hidden={query.isPending || unavailable}>
        <summary className='cursor-pointer text-sm font-medium'>
          {t('Search runtime logs')}
        </summary>
        <div className='mt-3 flex min-w-0 flex-col gap-4'>
          <RuntimeLogFilters
            categories={categories}
            loading={query.isFetching}
            onSearch={search}
          />
          {query.data && !unavailable && !query.isError && (
            <RuntimeLogResults
              data={query.data}
              categories={categories}
              loading={query.isFetching}
              onPage={(p, page_size) =>
                setParams({ ...params, page: p, page_size })
              }
            />
          )}
        </div>
      </details>
    </section>
  )
}
