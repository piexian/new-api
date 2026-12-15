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

import React, { useCallback, useEffect, useState } from 'react';
import {
  Button,
  Empty,
  Input,
  Modal,
  Select,
  Space,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { IconEyeOpened, IconRefresh, IconSearch } from '@douyinfe/semi-icons';
import {
  IllustrationNoResult,
  IllustrationNoResultDark,
} from '@douyinfe/semi-illustrations';
import { useTranslation } from 'react-i18next';
import CardPro from '../../common/ui/CardPro';
import CardTable from '../../common/ui/CardTable';
import { API, showError, timestamp2string } from '../../../helpers';
import { createCardProPagination } from '../../../helpers/utils';
import { useIsMobile } from '../../../hooks/common/useIsMobile';

const { Text } = Typography;

const CATEGORY_OPTIONS = [
  'auth',
  'credential',
  'account',
  'session',
  'admin',
  'finance',
  'data_access',
  'risk',
];

const OUTCOME_OPTIONS = ['success', 'failure', 'blocked', 'challenge', 'error'];

const CATEGORY_LABEL_KEYS = {
  auth: '身份验证',
  credential: '凭证',
  account: '账户',
  session: '会话',
  admin: '管理',
  finance: '财务',
  data_access: '数据访问',
  risk: '风控',
};

const OUTCOME_LABEL_KEYS = {
  success: '成功',
  failure: '失败',
  blocked: '已拦截',
  challenge: '需进一步验证',
  error: '异常',
};

const EMPTY_FILTERS = {
  category: '',
  outcome: '',
  action: '',
  userId: '',
  ip: '',
  requestId: '',
  keyword: '',
};

function outcomeTagColor(outcome) {
  switch (outcome) {
    case 'success':
      return 'green';
    case 'failure':
    case 'blocked':
      return 'red';
    case 'challenge':
    case 'error':
      return 'amber';
    default:
      return 'grey';
  }
}

function formatJsonDetails(raw) {
  if (!raw) return '-';
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

const AuditEventsTable = () => {
  const { t } = useTranslation();
  const isMobile = useIsMobile();
  const [filters, setFilters] = useState(EMPTY_FILTERS);
  const [appliedFilters, setAppliedFilters] = useState(EMPTY_FILTERS);
  const [activePage, setActivePage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [items, setItems] = useState([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [selectedEvent, setSelectedEvent] = useState(null);

  const loadEvents = useCallback(
    async (page, size, query) => {
      try {
        setLoading(true);
        const params = { p: page, page_size: size };
        if (query.category) params.category = query.category;
        if (query.outcome) params.outcome = query.outcome;
        if (query.action.trim()) params.action = query.action.trim();
        if (query.userId.trim()) {
          const parsed = parseInt(query.userId.trim(), 10);
          if (!Number.isNaN(parsed) && parsed > 0) {
            params.user_id = parsed;
          }
        }
        if (query.ip.trim()) params.ip = query.ip.trim();
        if (query.requestId.trim()) params.request_id = query.requestId.trim();
        if (query.keyword.trim()) params.keyword = query.keyword.trim();

        const res = await API.get('/api/audit-events/', { params });
        const { success, message, data } = res.data;
        if (success && data) {
          setItems(data.items || []);
          setTotal(data.total || 0);
        } else {
          showError(message || t('加载审计事件失败'));
        }
      } catch {
        showError(t('加载审计事件失败'));
      } finally {
        setLoading(false);
      }
    },
    [t],
  );

  useEffect(() => {
    loadEvents(activePage, pageSize, appliedFilters);
  }, [activePage, pageSize, appliedFilters, loadEvents]);

  const handleSearch = () => {
    setActivePage(1);
    setAppliedFilters({ ...filters });
  };

  const handleReset = () => {
    setFilters(EMPTY_FILTERS);
    setActivePage(1);
    setAppliedFilters(EMPTY_FILTERS);
  };

  const columns = [
    {
      title: t('时间'),
      dataIndex: 'created_at',
      width: 170,
      render: (ts) => (ts ? timestamp2string(ts) : '-'),
    },
    {
      title: t('分类'),
      dataIndex: 'category',
      width: 110,
      render: (val) => (
        <Tag size='small'>{val ? t(CATEGORY_LABEL_KEYS[val] ?? val) : '-'}</Tag>
      ),
    },
    {
      title: t('结果'),
      dataIndex: 'outcome',
      width: 95,
      render: (val) => (
        <Tag color={outcomeTagColor(val)} size='small'>
          {val ? t(OUTCOME_LABEL_KEYS[val] ?? val) : '-'}
        </Tag>
      ),
    },
    {
      title: t('动作'),
      dataIndex: 'action',
      width: 190,
      render: (val, record) => (
        <Text className='text-xs'>{record.action_label || val || '-'}</Text>
      ),
    },
    {
      title: t('操作者'),
      key: 'actor',
      width: 140,
      render: (_, record) =>
        record.actor_username || record.actor_user_id > 0
          ? `${record.actor_username || ''}${record.actor_user_id > 0 ? ` #${record.actor_user_id}` : ''}`.trim()
          : '-',
    },
    {
      title: t('目标用户'),
      key: 'target',
      width: 140,
      render: (_, record) =>
        record.target_username || record.target_user_id > 0
          ? `${record.target_username || ''}${record.target_user_id > 0 ? ` #${record.target_user_id}` : ''}`.trim()
          : '-',
    },
    {
      title: 'IP',
      dataIndex: 'ip',
      width: 135,
      render: (val) => <Text className='font-mono text-xs'>{val || '-'}</Text>,
    },
    {
      title: t('摘要'),
      dataIndex: 'summary',
      render: (val) => (
        <Text ellipsis={{ showTooltip: true }} style={{ maxWidth: 260 }}>
          {val || '-'}
        </Text>
      ),
    },
    {
      title: t('详情'),
      key: 'operate',
      width: 80,
      fixed: 'right',
      render: (_, record) => (
        <Button
          size='small'
          type='tertiary'
          icon={<IconEyeOpened />}
          onClick={() => setSelectedEvent(record)}
        />
      ),
    },
  ];

  return (
    <>
      <CardPro
        type='type2'
        searchArea={
          <div className='flex flex-wrap items-center gap-2'>
            <Select
              value={filters.category}
              onChange={(val) =>
                setFilters((prev) => ({ ...prev, category: val || '' }))
              }
              placeholder={t('全部分类')}
              showClear
              style={{ width: 135 }}
              optionList={CATEGORY_OPTIONS.map((cat) => ({
                label: t(CATEGORY_LABEL_KEYS[cat] ?? cat),
                value: cat,
              }))}
            />
            <Select
              value={filters.outcome}
              onChange={(val) =>
                setFilters((prev) => ({ ...prev, outcome: val || '' }))
              }
              placeholder={t('全部结果')}
              showClear
              style={{ width: 120 }}
              optionList={OUTCOME_OPTIONS.map((o) => ({
                label: t(OUTCOME_LABEL_KEYS[o] ?? o),
                value: o,
              }))}
            />
            <Input
              value={filters.action}
              onChange={(val) =>
                setFilters((prev) => ({ ...prev, action: val }))
              }
              placeholder={t('动作 (如 token.key_view)')}
              style={{ width: 185 }}
              onEnterPress={handleSearch}
            />
            <Input
              value={filters.userId}
              onChange={(val) =>
                setFilters((prev) => ({ ...prev, userId: val }))
              }
              placeholder={t('用户 ID')}
              style={{ width: 100 }}
              onEnterPress={handleSearch}
            />
            <Input
              value={filters.ip}
              onChange={(val) => setFilters((prev) => ({ ...prev, ip: val }))}
              placeholder='IP'
              style={{ width: 140 }}
              onEnterPress={handleSearch}
            />
            <Input
              value={filters.requestId}
              onChange={(val) =>
                setFilters((prev) => ({ ...prev, requestId: val }))
              }
              placeholder='Request ID'
              style={{ width: 165 }}
              onEnterPress={handleSearch}
            />
            <Input
              value={filters.keyword}
              onChange={(val) =>
                setFilters((prev) => ({ ...prev, keyword: val }))
              }
              placeholder={t('关键词')}
              style={{ width: 150 }}
              onEnterPress={handleSearch}
            />
            <Space>
              <Button
                type='primary'
                icon={<IconSearch />}
                onClick={handleSearch}
              >
                {t('查询')}
              </Button>
              <Button onClick={handleReset}>{t('重置')}</Button>
              <Button
                icon={<IconRefresh />}
                loading={loading}
                onClick={() => loadEvents(activePage, pageSize, appliedFilters)}
              >
                {t('刷新')}
              </Button>
            </Space>
          </div>
        }
        paginationArea={createCardProPagination({
          currentPage: activePage,
          pageSize: pageSize,
          total: total,
          onPageChange: (page) => setActivePage(page),
          onPageSizeChange: (size) => {
            setPageSize(size);
            setActivePage(1);
          },
          isMobile: isMobile,
          t: t,
        })}
        t={t}
      >
        <CardTable
          columns={columns}
          dataSource={items}
          rowKey='id'
          loading={loading}
          hidePagination={true}
          scroll={{ x: 'max-content' }}
          size='middle'
          empty={
            <Empty
              image={
                <IllustrationNoResult style={{ width: 150, height: 150 }} />
              }
              darkModeImage={
                <IllustrationNoResultDark style={{ width: 150, height: 150 }} />
              }
              description={t('暂无审计事件')}
              style={{ padding: 30 }}
            />
          }
        />
      </CardPro>

      <Modal
        title={t('审计事件详情')}
        visible={selectedEvent !== null}
        onCancel={() => setSelectedEvent(null)}
        footer={null}
        width={720}
        centered
      >
        {selectedEvent && (
          <div className='flex flex-col gap-3 text-xs'>
            <div className='grid grid-cols-1 sm:grid-cols-2 gap-2'>
              <div>
                <Text type='tertiary'>{t('时间')}: </Text>
                <Text className='font-mono'>
                  {selectedEvent.created_at
                    ? timestamp2string(selectedEvent.created_at)
                    : '-'}
                </Text>
              </div>
              <div>
                <Text type='tertiary'>Request ID: </Text>
                <Text className='font-mono'>
                  {selectedEvent.request_id || '-'}
                </Text>
              </div>
              <div>
                <Text type='tertiary'>{t('动作')}: </Text>
                <Text>
                  {selectedEvent.action_label || '-'}
                  <Text className='font-mono' type='tertiary'>
                    {' '}
                    {selectedEvent.action}
                  </Text>
                </Text>
              </div>
              <div>
                <Text type='tertiary'>{t('认证方式')}: </Text>
                <Text className='font-mono'>
                  {selectedEvent.auth_method_label ||
                    selectedEvent.auth_method ||
                    '-'}
                </Text>
              </div>
              <div>
                <Text type='tertiary'>{t('操作者')}: </Text>
                <Text>
                  {selectedEvent.actor_username || '-'} (ID:{' '}
                  {selectedEvent.actor_user_id})
                </Text>
              </div>
              <div>
                <Text type='tertiary'>{t('目标用户')}: </Text>
                <Text>
                  {selectedEvent.target_username || '-'} (ID:{' '}
                  {selectedEvent.target_user_id})
                </Text>
              </div>
              <div>
                <Text type='tertiary'>IP: </Text>
                <Text className='font-mono'>{selectedEvent.ip || '-'}</Text>
              </div>
              <div>
                <Text type='tertiary'>{t('对端 IP')}: </Text>
                <Text className='font-mono'>
                  {selectedEvent.peer_ip || '-'}
                </Text>
              </div>
              <div>
                <Text type='tertiary'>{t('路由')}: </Text>
                <Text className='font-mono'>
                  {selectedEvent.method}{' '}
                  {selectedEvent.route || selectedEvent.path || '-'} (
                  {selectedEvent.http_status || '-'})
                </Text>
              </div>
              <div>
                <Text type='tertiary'>CF-Ray: </Text>
                <Text className='font-mono'>{selectedEvent.cf_ray || '-'}</Text>
              </div>
              <div>
                <Text type='tertiary'>{t('资源')}: </Text>
                <Text className='font-mono'>
                  {selectedEvent.resource_type
                    ? `${selectedEvent.resource_type_label || selectedEvent.resource_type}:${selectedEvent.resource_id}`
                    : '-'}
                </Text>
              </div>
            </div>
            <div>
              <Text type='tertiary'>User-Agent</Text>
              <div
                className='mt-1 p-2 rounded font-mono break-all'
                style={{ backgroundColor: 'var(--semi-color-fill-0)' }}
              >
                {selectedEvent.user_agent || '-'}
              </div>
            </div>
            <div>
              <Text type='tertiary'>{t('摘要')}</Text>
              <div
                className='mt-1 p-2 rounded break-words'
                style={{ backgroundColor: 'var(--semi-color-fill-0)' }}
              >
                {selectedEvent.summary || '-'}
              </div>
            </div>
            <div>
              <Text type='tertiary'>{t('详情')}</Text>
              <pre
                className='mt-1 p-2 rounded font-mono overflow-auto max-h-72'
                style={{ backgroundColor: 'var(--semi-color-fill-0)' }}
              >
                {formatJsonDetails(selectedEvent.details)}
              </pre>
            </div>
          </div>
        )}
      </Modal>
    </>
  );
};

export default AuditEventsTable;
