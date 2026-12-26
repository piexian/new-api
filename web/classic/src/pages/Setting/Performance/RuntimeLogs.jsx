/*
Copyright (C) 2025 QuantumNous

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

import React, { useEffect, useState } from 'react';
import {
  Banner,
  Button,
  Descriptions,
  Form,
  Modal,
  Pagination,
  Spin,
  Table,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';

import { API, showError } from '../../../helpers';

const { Text } = Typography;

const CATEGORIES = [
  'system',
  'access',
  'relay',
  'distributor',
  'database',
  'cache',
  'auth',
  'channel',
  'task',
  'recovery',
];
const LEVELS = ['DEBUG', 'INFO', 'WARN', 'ERROR', 'FATAL'];

function formatTime(timestamp) {
  return timestamp
    ? new Date(timestamp).toLocaleString(undefined, {
        dateStyle: 'medium',
        timeStyle: 'medium',
      })
    : '—';
}

function toUnix(value) {
  if (!value) return undefined;
  const timestamp = value instanceof Date ? value : new Date(value);
  return Number.isNaN(timestamp.getTime())
    ? undefined
    : Math.floor(timestamp.getTime() / 1000);
}

function RuntimeLogDetails({ log, category, onCancel }) {
  const { t } = useTranslation();
  const details = [
    { key: t('Event ID'), value: log.event_id },
    { key: t('Time'), value: formatTime(log.created_at) },
    { key: t('Log level'), value: log.level },
    { key: t('Category'), value: category },
    { key: t('Instance ID'), value: log.instance_id },
    { key: t('Request ID'), value: log.request_id },
    { key: t('User ID'), value: log.user_id },
    { key: t('Token ID'), value: log.token_id },
    { key: t('Model Name'), value: log.model_name },
    { key: t('Group'), value: log.group_name },
    { key: t('Channel ID'), value: log.channel_id },
    { key: t('Request method'), value: log.method },
    { key: t('Path'), value: log.path },
    { key: t('Status Code'), value: log.status_code },
    { key: t('Duration (ms)'), value: log.duration_ms },
    { key: t('Error code'), value: log.error_code },
    { key: t('Repeat count'), value: log.repeat_count },
    { key: t('First seen'), value: formatTime(log.first_seen_at) },
    { key: t('Last Seen'), value: formatTime(log.last_seen_at) },
  ];

  return (
    <Modal
      title={t('Log Details')}
      visible
      onCancel={onCancel}
      footer={null}
      width={720}
      bodyStyle={{
        maxHeight: '70vh',
        overflow: 'auto',
        overflowWrap: 'anywhere',
      }}
    >
      <div style={{ overflowWrap: 'anywhere', marginBottom: 16 }}>
        <Text type='tertiary'>{t('Log message')}</Text>
        <div style={{ whiteSpace: 'pre-wrap', fontFamily: 'monospace' }}>
          {log.message || '—'}
        </div>
      </div>
      <Descriptions data={details} />
    </Modal>
  );
}

function RuntimeLogFilters({ loading, onSearch }) {
  const { t } = useTranslation();
  const [formApi, setFormApi] = useState(null);
  const categories = CATEGORIES.map((value) => ({
    value,
    label: t(value[0].toUpperCase() + value.slice(1)),
  }));

  function submit(values) {
    const filters = { ...values };
    if (Array.isArray(filters.dateRange)) {
      filters.start_timestamp = toUnix(filters.dateRange[0]);
      filters.end_timestamp = toUnix(filters.dateRange[1]);
    }
    delete filters.dateRange;
    if (
      filters.min_repeat !== undefined &&
      filters.min_repeat !== '' &&
      (Number.isNaN(Number(filters.min_repeat)) ||
        Number(filters.min_repeat) < 1)
    ) {
      showError(t('Minimum repeat count must be at least 1.'));
      return;
    }
    for (const key of ['user_id', 'channel_id', 'status_code', 'min_repeat']) {
      if (filters[key] !== undefined && filters[key] !== '') {
        filters[key] = Number(filters[key]);
      }
    }
    onSearch(
      Object.fromEntries(
        Object.entries(filters).filter(
          ([, value]) => value !== '' && value !== undefined,
        ),
      ),
    );
  }

  return (
    <Form
      getFormApi={setFormApi}
      onSubmit={submit}
      allowEmpty
      autoComplete='off'
      layout='vertical'
      stopValidateWithError={false}
    >
      <div className='flex flex-col gap-2'>
        <div className='grid grid-cols-1 gap-2 md:grid-cols-2 lg:grid-cols-4'>
          <div className='col-span-1 lg:col-span-2'>
            <Form.DatePicker
              field='dateRange'
              className='w-full'
              type='dateTimeRange'
              placeholder={[t('Start Time'), t('End Time')]}
              showClear
              pure
              size='small'
            />
          </div>
          <Form.Select
            field='level'
            label={t('Log level')}
            optionList={LEVELS.map((value) => ({ value, label: value }))}
            placeholder={t('All')}
            showClear
            pure
            size='small'
          />
          <Form.Select
            field='category'
            label={t('Category')}
            optionList={categories}
            placeholder={t('All')}
            showClear
            pure
            size='small'
          />
          <Form.Input
            field='keyword'
            label={t('Keyword')}
            showClear
            pure
            size='small'
          />
          <Form.Input
            field='request_id'
            label={t('Request ID')}
            showClear
            pure
            size='small'
          />
          <Form.Input
            field='user_id'
            label={t('User ID')}
            showClear
            pure
            size='small'
          />
          <Form.Input
            field='model_name'
            label={t('Model Name')}
            showClear
            pure
            size='small'
          />
          <Form.Input
            field='channel_id'
            label={t('Channel ID')}
            showClear
            pure
            size='small'
          />
          <Form.Input
            field='status_code'
            label={t('Status Code')}
            showClear
            pure
            size='small'
          />
          <Form.Input
            field='instance_id'
            label={t('Instance ID')}
            showClear
            pure
            size='small'
          />
          <Form.Input
            field='min_repeat'
            label={t('Minimum repeat count')}
            showClear
            pure
            size='small'
          />
        </div>
        <div className='flex items-center justify-end gap-2'>
          <Button
            type='tertiary'
            htmlType='submit'
            loading={loading}
            size='small'
          >
            {t('Search')}
          </Button>
          <Button
            type='tertiary'
            size='small'
            onClick={() => {
              formApi?.reset();
              onSearch({});
            }}
          >
            {t('Reset')}
          </Button>
        </div>
      </div>
    </Form>
  );
}

export default function RuntimeLogs() {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(false);
  const [status, setStatus] = useState(null);
  const [items, setItems] = useState([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [filters, setFilters] = useState({});
  const [selected, setSelected] = useState(null);

  async function fetchRuntimeLogs(
    nextFilters = filters,
    nextPage = page,
    nextPageSize = pageSize,
  ) {
    setLoading(true);
    setError(false);
    try {
      const res = await API.get('/api/performance/runtime-logs', {
        params: { ...nextFilters, page: nextPage, page_size: nextPageSize },
        skipErrorHandler: true,
      });
      if (!res.data.success) throw new Error(res.data.message);
      const data = res.data.data;
      setStatus(data.status);
      setItems(data.items || []);
      setTotal(data.total || 0);
      setPage(data.page || nextPage);
      setPageSize(data.page_size || nextPageSize);
    } catch {
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    fetchRuntimeLogs();
  }, []);

  const categories = Object.fromEntries(
    CATEGORIES.map((value) => [
      value,
      value === 'distributor'
        ? t('Distributor')
        : t(value[0].toUpperCase() + value.slice(1)),
    ]),
  );
  const modes = {
    file: t('File'),
    database: t('Database'),
    both: t('File and database'),
  };
  const unavailable =
    status && (status.mode === 'file' || !status.database_ready);
  const columns = [
    { title: t('Time'), dataIndex: 'created_at', render: formatTime },
    {
      title: t('Log level'),
      dataIndex: 'level',
      render: (value) => (
        <Tag color={['ERROR', 'FATAL'].includes(value) ? 'red' : 'blue'}>
          {value}
        </Tag>
      ),
    },
    {
      title: t('Category'),
      dataIndex: 'category',
      render: (value) => categories[value] || value,
    },
    {
      title: t('Log message'),
      dataIndex: 'message',
      render: (value) => (
        <div
          style={{
            maxWidth: 360,
            overflow: 'hidden',
            textOverflow: 'ellipsis',
          }}
        >
          {value || '—'}
        </div>
      ),
    },
    { title: t('Repeat count'), dataIndex: 'repeat_count' },
    {
      title: t('Details'),
      render: (_, log) => (
        <Button type='tertiary' size='small' onClick={() => setSelected(log)}>
          {t('Details')}
        </Button>
      ),
    },
  ];

  return (
    <Form.Section text={t('Runtime logs')}>
      <div className='flex flex-col gap-3'>
        {status && (
          <Descriptions
            data={[
              { key: t('Mode'), value: modes[status.mode] || status.mode },
              {
                key: t('Database ready'),
                value: status.database_ready ? t('Yes') : t('No'),
              },
              {
                key: t('File fallback'),
                value: status.fallback ? t('Yes') : t('No'),
              },
              {
                key: t('Write queue'),
                value:
                  String(status.queue_length) +
                  ' / ' +
                  String(status.queue_capacity),
              },
              { key: t('Write failures'), value: status.write_failures },
              { key: t('Dropped logs'), value: status.dropped },
              { key: t('Total'), value: status.total },
              { key: t('Instance ID'), value: status.instance_id || '—' },
            ]}
          />
        )}
        {unavailable && (
          <Banner
            type='warning'
            description={t(
              'To query runtime logs, enable database logging and make sure the database is available.',
            )}
          />
        )}
        {error && (
          <Banner
            type='danger'
            description={t('Failed to load runtime logs.')}
          />
        )}
        {!unavailable && !error && (
          <details>
            <summary className='cursor-pointer text-sm font-medium'>
              {t('Search runtime logs')}
            </summary>
            <div className='mt-3 flex flex-col gap-3'>
              <RuntimeLogFilters
                loading={loading}
                onSearch={(nextFilters) => {
                  setFilters(nextFilters);
                  setPage(1);
                  fetchRuntimeLogs(nextFilters, 1, pageSize);
                }}
              />
              <Spin spinning={loading}>
                <Table
                  columns={columns}
                  dataSource={items}
                  rowKey='event_id'
                  scroll={{ x: 'max-content' }}
                  pagination={false}
                  empty={<Banner type='info' description={t('No data')} />}
                />
                <div className='mt-3 flex justify-end'>
                  <Pagination
                    currentPage={page}
                    pageSize={pageSize}
                    total={total}
                    showSizeChanger
                    pageSizeOpts={[10, 20, 50, 100]}
                    onChange={(nextPage, nextPageSize) => {
                      setPage(nextPage);
                      setPageSize(nextPageSize);
                      fetchRuntimeLogs(filters, nextPage, nextPageSize);
                    }}
                  />
                </div>
              </Spin>
            </div>
          </details>
        )}
        <div className='flex justify-end'>
          <Button
            type='tertiary'
            loading={loading}
            onClick={() => fetchRuntimeLogs()}
            size='small'
          >
            {t('Refresh')}
          </Button>
        </div>
        {selected && (
          <RuntimeLogDetails
            log={selected}
            category={categories[selected.category] || selected.category}
            onCancel={() => setSelected(null)}
          />
        )}
      </div>
    </Form.Section>
  );
}
