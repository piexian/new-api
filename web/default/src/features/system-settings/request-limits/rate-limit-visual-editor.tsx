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
import { useQuery } from '@tanstack/react-query'
import { Plus, Search } from 'lucide-react'
import { useState, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import { StaticRowActions } from '@/components/data-table/static/static-row-actions'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { getGroups } from '@/features/users/api'

import { safeJsonParseWithValidation } from '../utils/json-parser'
import { isObjectRecord } from '../utils/json-validators'
import {
  RateLimitDialog,
  type RateLimitEditorMode,
  type RateLimitEntryData,
} from './rate-limit-dialog'

type RateLimitVisualEditorProps = {
  value: string
  onChange: (value: string) => void
  mode?: RateLimitEditorMode
}
type RateLimitEntry = RateLimitEntryData

export function RateLimitVisualEditor({
  value,
  onChange,
  mode = 'rate',
}: RateLimitVisualEditorProps) {
  const { t } = useTranslation()
  const isConcurrency = mode === 'concurrency'
  const [searchText, setSearchText] = useState('')
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editData, setEditData] = useState<RateLimitEntry | null>(null)

  const { data: groupsData } = useQuery({
    queryKey: ['groups'],
    queryFn: getGroups,
    staleTime: 5 * 60 * 1000,
  })

  const groupOptions = useMemo(() => {
    const raw = Array.isArray(groupsData?.data) ? groupsData.data : []
    return [...raw].sort((a, b) => {
      if (a === 'default') return -1
      if (b === 'default') return 1
      return a.localeCompare(b)
    })
  }, [groupsData?.data])

  const rateLimits = useMemo(() => {
    if (!value || value.trim() === '') return []

    const parsed = safeJsonParseWithValidation<Record<string, unknown>>(value, {
      fallback: {},
      validator: isObjectRecord,
      validatorMessage: 'Rate limits must be a JSON object',
      context: 'rate limits',
    })

    return Object.entries(parsed)
      .map(([groupName, limits]): RateLimitEntry | null => {
        if (
          isConcurrency
            ? typeof limits === 'number'
            : Array.isArray(limits) &&
              limits.length === 2 &&
              typeof limits[0] === 'number' &&
              typeof limits[1] === 'number'
        ) {
          return isConcurrency
            ? { groupName, maxConcurrent: limits as number }
            : {
                groupName,
                maxRequests: (limits as number[])[0],
                maxSuccess: (limits as number[])[1],
              }
        }
        return null
      })
      .filter((item): item is RateLimitEntry => item !== null)
  }, [value, isConcurrency])

  const filteredRateLimits = useMemo(() => {
    if (!searchText) return rateLimits
    const lowerSearch = searchText.toLowerCase()
    return rateLimits.filter((limit) =>
      limit.groupName.toLowerCase().includes(lowerSearch)
    )
  }, [rateLimits, searchText])

  const configuredGroups = useMemo(
    () => rateLimits.map((limit) => limit.groupName),
    [rateLimits]
  )

  const hasAvailableGroup = useMemo(() => {
    const configured = new Set(configuredGroups)
    return groupOptions.some((name) => !configured.has(name))
  }, [groupOptions, configuredGroups])

  const handleSave = (data: RateLimitEntryData) => {
    const parsed = safeJsonParseWithValidation<Record<string, unknown>>(value, {
      fallback: {},
      validator: isObjectRecord,
      silent: true,
    })

    if (editData && editData.groupName !== data.groupName) {
      delete parsed[editData.groupName]
    }

    parsed[data.groupName] = isConcurrency
      ? (data.maxConcurrent ?? 0)
      : [data.maxRequests ?? 0, data.maxSuccess ?? 1]
    onChange(JSON.stringify(parsed, null, 2))
  }

  const handleDelete = (groupName: string) => {
    const parsed = safeJsonParseWithValidation<Record<string, unknown>>(value, {
      fallback: {},
      validator: isObjectRecord,
      silent: true,
    })

    delete parsed[groupName]

    onChange(JSON.stringify(parsed, null, 2))
  }

  const handleEdit = (limit: RateLimitEntry) => {
    setEditData(limit)
    setDialogOpen(true)
  }

  const handleAdd = () => {
    setEditData(null)
    setDialogOpen(true)
  }

  return (
    <div className='space-y-4'>
      <div className='flex items-center gap-4'>
        <div className='relative flex-1'>
          <Search className='text-muted-foreground absolute top-2.5 left-2.5 h-4 w-4' />
          <Input
            placeholder={t('Search group names...')}
            value={searchText}
            onChange={(e) => setSearchText(e.target.value)}
            className='pl-9'
          />
        </div>
        <Button type='button' disabled={!hasAvailableGroup} onClick={handleAdd}>
          <Plus className='mr-2 h-4 w-4' />
          {t('Add group')}
        </Button>
      </div>

      <StaticDataTable
        data={filteredRateLimits}
        getRowKey={(limit) => limit.groupName}
        emptyContent={(() => {
          if (searchText) {
            return t('No groups match your search')
          }
          if (isConcurrency) {
            return t(
              'No group concurrency limits configured. Click "Add group" to get started.'
            )
          }
          return t(
            'No group-based rate limits configured. Click "Add group" to get started.'
          )
        })()}
        columns={[
          {
            id: 'group',
            header: t('Group Name'),
            cellClassName: 'font-medium',
            cell: (limit) => limit.groupName,
          },
          ...(isConcurrency
            ? [
                {
                  id: 'max-concurrent',
                  header: t('Max Concurrent'),
                  className: 'text-right',
                  cellClassName: 'text-right',
                  cell: (limit: RateLimitEntry) => (
                    <span className='font-mono'>
                      {(limit.maxConcurrent ?? 0) === 0
                        ? t('Unlimited')
                        : (limit.maxConcurrent ?? 0).toLocaleString()}
                    </span>
                  ),
                },
              ]
            : [
                {
                  id: 'max-requests',
                  header: t('Max Requests (incl. failures)'),
                  className: 'text-right',
                  cellClassName: 'text-right',
                  cell: (limit: RateLimitEntry) => (
                    <span className='font-mono'>
                      {(limit.maxRequests ?? 0) === 0
                        ? t('Unlimited')
                        : (limit.maxRequests ?? 0).toLocaleString()}
                    </span>
                  ),
                },
                {
                  id: 'max-success',
                  header: t('Max Success'),
                  className: 'text-right',
                  cellClassName: 'text-right',
                  cell: (limit: RateLimitEntry) => (
                    <span className='font-mono'>
                      {(limit.maxSuccess ?? 1).toLocaleString()}
                    </span>
                  ),
                },
              ]),
          {
            id: 'actions',
            header: t('Actions'),
            className: 'text-right',
            cellClassName: 'text-right',
            cell: (limit) => (
              <StaticRowActions
                editLabel={t('Edit')}
                deleteLabel={t('Delete')}
                menuLabel={t('Open menu')}
                onEdit={() => handleEdit(limit)}
                onDelete={() => handleDelete(limit.groupName)}
              />
            ),
          },
        ]}
      />

      <RateLimitDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        onSave={handleSave}
        editData={editData}
        mode={mode}
        groupOptions={groupOptions}
        configuredGroups={configuredGroups}
      />
    </div>
  )
}
