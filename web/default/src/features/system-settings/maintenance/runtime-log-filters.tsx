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
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import { Button } from '@/components/ui/button'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'

const filterSchema = z
  .object({
    start_timestamp: z.string(),
    end_timestamp: z.string(),
    level: z.string(),
    category: z.string(),
    request_id: z.string().trim(),
    user_id: z.string(),
    model_name: z.string().trim(),
    channel_id: z.string(),
    status_code: z.string(),
    keyword: z.string().trim(),
    instance_id: z.string().trim(),
    min_repeat: z.string().regex(/^$|^0*[1-9][0-9]*$/),
  })
  .partial()
  .refine(
    ({ start_timestamp, end_timestamp }) =>
      !start_timestamp ||
      !end_timestamp ||
      Date.parse(start_timestamp) <= Date.parse(end_timestamp),
    { path: ['end_timestamp'] }
  )

type FilterForm = z.infer<typeof filterSchema>
export type LogFilters = Partial<Record<keyof FilterForm, string | number>>

const levels = ['DEBUG', 'INFO', 'WARN', 'ERROR', 'FATAL']

function queryFilters(values: FilterForm): LogFilters {
  const filters: LogFilters = {}
  for (const key of Object.keys(values) as (keyof FilterForm)[]) {
    const value = values[key]
    if (!value) continue
    if (key === 'start_timestamp' || key === 'end_timestamp') {
      filters[key] = Math.floor(Date.parse(value) / 1000)
    } else {
      filters[key] = value
    }
  }
  return filters
}

type FilterProps = {
  categories: Record<string, string>
  loading: boolean
  onSearch: (filters: LogFilters) => void
}

export function RuntimeLogFilters(props: FilterProps) {
  const { t } = useTranslation()
  const form = useForm<FilterForm>({ resolver: zodResolver(filterSchema) })
  const fields = [
    ['start_timestamp', t('Start Time'), 'datetime-local'],
    ['end_timestamp', t('End Time'), 'datetime-local'],
    ['keyword', t('Keyword'), 'text'],
    ['request_id', t('Request ID'), 'text'],
    ['user_id', t('User ID'), 'integer'],
    ['model_name', t('Model Name'), 'text'],
    ['channel_id', t('Channel ID'), 'integer'],
    ['status_code', t('Status Code'), 'integer'],
    ['instance_id', t('Instance ID'), 'text'],
    ['min_repeat', t('Minimum repeat count'), 'integer'],
  ] as const

  return (
    <form
      className='flex flex-col gap-3'
      onSubmit={form.handleSubmit((values) =>
        props.onSearch(queryFilters(values))
      )}
    >
      <FieldGroup className='grid gap-3 sm:grid-cols-2 xl:grid-cols-3'>
        <Field>
          <FieldLabel htmlFor='runtime-level'>{t('Log level')}</FieldLabel>
          <NativeSelect id='runtime-level' {...form.register('level')}>
            <NativeSelectOption value=''>{t('All')}</NativeSelectOption>
            {levels.map((level) => (
              <NativeSelectOption key={level} value={level}>
                {level}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Field>
        <Field>
          <FieldLabel htmlFor='runtime-category'>{t('Category')}</FieldLabel>
          <NativeSelect id='runtime-category' {...form.register('category')}>
            <NativeSelectOption value=''>{t('All')}</NativeSelectOption>
            {Object.entries(props.categories).map(([key, label]) => (
              <NativeSelectOption key={key} value={key}>
                {label}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Field>
        {fields.map(([name, label, kind]) => (
          <Field key={name} className='min-w-0'>
            <FieldLabel htmlFor={`runtime-${name}`}>{label}</FieldLabel>
            <Input
              id={`runtime-${name}`}
              type={kind === 'integer' ? 'text' : kind}
              step={kind === 'datetime-local' ? 1 : undefined}
              inputMode={kind === 'integer' ? 'numeric' : undefined}
              pattern={kind === 'integer' ? '[0-9]+' : undefined}
              {...form.register(name)}
            />
          </Field>
        ))}
      </FieldGroup>
      {form.formState.errors.end_timestamp && (
        <p role='alert' className='text-destructive text-sm'>
          {t('End time cannot be earlier than start time.')}
        </p>
      )}
      {form.formState.errors.min_repeat && (
        <p role='alert' className='text-destructive text-sm'>
          {t('Minimum repeat count must be at least 1.')}
        </p>
      )}
      <div className='flex gap-2'>
        <Button type='submit' disabled={props.loading}>
          {t('Search')}
        </Button>
        <Button
          type='button'
          variant='outline'
          disabled={props.loading}
          onClick={() => {
            form.reset()
            props.onSearch({})
          }}
        >
          {t('Reset')}
        </Button>
      </div>
    </form>
  )
}
