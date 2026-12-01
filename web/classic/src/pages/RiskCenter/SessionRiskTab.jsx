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

import React, { useCallback, useEffect, useState } from 'react';
import {
  Banner,
  Button,
  Card,
  Checkbox,
  DatePicker,
  Input,
  Modal,
  Select,
  Space,
  Switch,
  TabPane,
  Tabs,
  Tag,
  TextArea,
  Typography,
} from '@douyinfe/semi-ui';
import dayjs from 'dayjs';
import { Ban, CheckCircle2, Eye, Plus, RotateCcw, Search } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import CardTable from '../../components/common/ui/CardTable';
import { DATE_RANGE_PRESETS } from '../../constants/console.constants';
import { API, showError, showSuccess, timestamp2string } from '../../helpers';
import { useIsMobile } from '../../hooks/common/useIsMobile';

const { Text, Title } = Typography;
const PAGE_SIZE = 10;
const KINDS = ['all', 'session', 'cache'];
const defaultDateRange = () => [
  dayjs().subtract(29, 'day').startOf('day').toDate(),
  dayjs().endOf('day').toDate(),
];
const toUnix = (date) =>
  date ? Math.floor(new Date(date).getTime() / 1000) : undefined;
const normalizeKind = (value) =>
  value === 'session' || value === 'cache' ? value : 'all';
const parseUserIdsInput = (raw) => {
  const seen = new Set();
  const out = [];
  for (const part of String(raw || '').split(/[\s,，]+/)) {
    const id = Number(part.trim());
    if (Number.isInteger(id) && id > 0 && !seen.has(id)) {
      seen.add(id);
      out.push(id);
    }
  }
  return out;
};

const SessionRiskTab = () => {
  const { t } = useTranslation();
  const isMobile = useIsMobile();
  const [activeTab, setActiveTab] = useState('shared');
  const [kind, setKind] = useState('all');
  const [dateRange, setDateRange] = useState(defaultDateRange);
  const [includeDisabled, setIncludeDisabled] = useState(false);
  const [includePassed, setIncludePassed] = useState(false);
  const [recordingEnabled, setRecordingEnabled] = useState(false);
  const [recordingLoading, setRecordingLoading] = useState(false);
  const [items, setItems] = useState([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [window, setWindow] = useState({ start: 0, end: 0 });
  const [keywordInput, setKeywordInput] = useState('');
  const [keyword, setKeyword] = useState('');

  const [passes, setPasses] = useState([]);
  const [passesLoading, setPassesLoading] = useState(false);
  const [passPage, setPassPage] = useState(1);
  const [passTotal, setPassTotal] = useState(0);
  const [passKeywordInput, setPassKeywordInput] = useState('');
  const [passKeyword, setPassKeyword] = useState('');

  const [selectedItem, setSelectedItem] = useState(null);
  const [selectedUserIds, setSelectedUserIds] = useState([]);
  const [banReason, setBanReason] = useState('');
  const [banDuration, setBanDuration] = useState(0);
  const [banLoading, setBanLoading] = useState(false);

  const [passModalVisible, setPassModalVisible] = useState(false);
  const [passIdentifierReadOnly, setPassIdentifierReadOnly] = useState(false);
  const [passIdentifier, setPassIdentifier] = useState('');
  const [passKind, setPassKind] = useState('all');
  const [passNote, setPassNote] = useState('');
  const [passRetrigger, setPassRetrigger] = useState(false);
  const [passUserIdsText, setPassUserIdsText] = useState('');
  const [passSubmitting, setPassSubmitting] = useState(false);

  const [revokeTarget, setRevokeTarget] = useState(null);
  const [revokeLoading, setRevokeLoading] = useState(false);

  const filterKindLabel = (value) => {
    if (value === 'all') return t('All');
    if (value === 'cache') return t('Cache Key');
    return t('Session ID');
  };

  const itemKindLabel = (value) => {
    if (value === 'cache') return t('Cache Key');
    if (value === 'session') return t('Session ID');
    return t('Session + Cache');
  };

  const fetchConfig = useCallback(async () => {
    try {
      const response = await API.get('/api/risk/session/config');
      if (response.data.success) {
        setRecordingEnabled(
          Boolean(response.data.data?.session_recording_enabled),
        );
      }
    } catch (error) {
      showError(error);
    }
  }, []);

  const toggleRecording = async (checked) => {
    setRecordingLoading(true);
    try {
      const response = await API.put('/api/risk/session/config', {
        session_recording_enabled: checked,
      });
      if (!response.data.success) {
        showError(response.data.message);
        return;
      }
      setRecordingEnabled(checked);
      showSuccess(t('Settings saved'));
    } catch (error) {
      showError(error);
    } finally {
      setRecordingLoading(false);
    }
  };

  const fetchShared = useCallback(
    async (targetPage = page, targetKeyword = keyword, overrides = {}) => {
      const currentKind = overrides.kind ?? kind;
      const [rangeStart, rangeEnd] = overrides.dateRange ?? dateRange;
      const nextIncludeDisabled = overrides.includeDisabled ?? includeDisabled;
      const nextIncludePassed = overrides.includePassed ?? includePassed;
      const start = toUnix(rangeStart);
      const end = toUnix(rangeEnd);
      setLoading(true);
      try {
        const response = await API.get('/api/risk/session/shared', {
          params: {
            kind: currentKind,
            p: targetPage,
            page_size: PAGE_SIZE,
            keyword: targetKeyword || undefined,
            start_timestamp: start,
            end_timestamp: end,
            include_disabled: nextIncludeDisabled ? 'true' : undefined,
            include_passed: nextIncludePassed ? 'true' : undefined,
          },
        });
        if (!response.data.success) {
          showError(response.data.message);
          return;
        }
        const data = response.data.data;
        setItems(data?.items || []);
        setTotal(data?.total || 0);
        setPage(data?.page || targetPage);
        setWindow({ start: data?.start || start, end: data?.end || end });
      } catch (error) {
        showError(error);
      } finally {
        setLoading(false);
      }
    },
    [kind, keyword, page, dateRange, includeDisabled, includePassed],
  );

  const fetchPasses = useCallback(
    async (targetPage = passPage, targetKeyword = passKeyword) => {
      setPassesLoading(true);
      try {
        const response = await API.get('/api/risk/session/passes', {
          params: {
            p: targetPage,
            page_size: PAGE_SIZE,
            keyword: targetKeyword || undefined,
          },
        });
        if (!response.data.success) {
          showError(response.data.message);
          return;
        }
        const data = response.data.data;
        setPasses(data?.items || []);
        setPassTotal(data?.total || 0);
        setPassPage(data?.page || targetPage);
      } catch (error) {
        showError(error);
      } finally {
        setPassesLoading(false);
      }
    },
    [passPage, passKeyword],
  );

  useEffect(() => {
    fetchConfig();
    fetchShared(1, '');
    fetchPasses(1, '');
  }, []);

  const applySearch = () => {
    const value = keywordInput.trim();
    setKeyword(value);
    fetchShared(1, value);
  };

  const applyPassSearch = () => {
    const value = passKeywordInput.trim();
    setPassKeyword(value);
    fetchPasses(1, value);
  };

  const changeKind = (value) => {
    setKind(value);
    fetchShared(1, keyword, { kind: value });
  };

  const changeDateRange = (value) => {
    const next = Array.isArray(value) && value.length === 2 ? value : [];
    setDateRange(next);
    fetchShared(1, keyword, { dateRange: next });
  };

  const changeIncludeDisabled = (checked) => {
    setIncludeDisabled(checked);
    fetchShared(1, keyword, { includeDisabled: checked });
  };

  const changeIncludePassed = (checked) => {
    setIncludePassed(checked);
    fetchShared(1, keyword, { includePassed: checked });
  };

  const openReview = (item) => {
    setSelectedItem(item);
    const enabledUserIds = (item.users || [])
      .filter((user) => !user.disabled)
      .map((user) => user.user_id);
    const defaultIds =
      item.pass_info?.retrigger_on_new_user && item.new_user_ids?.length
        ? item.new_user_ids.filter((id) => enabledUserIds.includes(id))
        : enabledUserIds;
    setSelectedUserIds(defaultIds);
    if (item.kind === 'session') {
      setBanReason(t('Administrator confirmed shared session ID abuse'));
    } else if (item.kind === 'cache') {
      setBanReason(t('Administrator confirmed shared cache key abuse'));
    } else {
      setBanReason(t('Administrator confirmed shared identifier abuse'));
    }
    setBanDuration(0);
  };

  const closeReview = () => {
    if (banLoading) return;
    setSelectedItem(null);
  };

  const openPassModalFromItem = (item) => {
    const enabledUserIds = (item.users || [])
      .filter((user) => !user.disabled)
      .map((user) => user.user_id);
    setPassIdentifierReadOnly(true);
    setPassIdentifier(item.identifier);
    setPassKind(normalizeKind(item.kind));
    setPassNote(item.pass_info?.note || '');
    setPassRetrigger(Boolean(item.pass_info?.retrigger_on_new_user));
    setPassUserIdsText(enabledUserIds.join(', '));
    setPassModalVisible(true);
  };

  const openManualPassModal = () => {
    setPassIdentifierReadOnly(false);
    setPassIdentifier('');
    setPassKind('all');
    setPassNote('');
    setPassRetrigger(false);
    setPassUserIdsText('');
    setPassModalVisible(true);
  };

  const toggleUser = (userId, checked) => {
    setSelectedUserIds((current) =>
      checked
        ? [...new Set([...current, userId])]
        : current.filter((id) => id !== userId),
    );
  };

  const confirmBan = async () => {
    if (!selectedItem || !selectedUserIds.length || !banReason.trim()) return;
    setBanLoading(true);
    try {
      const response = await API.post('/api/risk/session/shared/ban-users', {
        kind,
        identifier: selectedItem.identifier,
        start: window.start,
        end: window.end,
        user_ids: selectedUserIds,
        reason: banReason.trim(),
        duration_minutes: Number(banDuration),
      });
      if (!response.data.success) {
        showError(response.data.message);
        return;
      }
      const result = response.data.data;
      if (result?.failures?.length) {
        Modal.error({
          title: t('Ban completed with failures'),
          content: result.failures.map((failure) => (
            <div key={failure.id}>
              #{failure.id}: {failure.message}
            </div>
          )),
        });
      } else {
        showSuccess(t('Account banned successfully'));
      }
      setSelectedItem(null);
      await fetchShared(page, keyword);
    } catch (error) {
      showError(error);
    } finally {
      setBanLoading(false);
    }
  };

  const submitPass = async () => {
    const trimmedIdentifier = passIdentifier.trim();
    if (!trimmedIdentifier) return;
    setPassSubmitting(true);
    try {
      const response = await API.post('/api/risk/session/shared/pass', {
        identifier: trimmedIdentifier,
        kind: passKind,
        note: passNote.trim(),
        retrigger_on_new_user: passRetrigger,
        user_ids: parseUserIdsInput(passUserIdsText),
      });
      if (!response.data.success) {
        showError(response.data.message);
        return;
      }
      showSuccess(t('Identifier passed'));
      setPassModalVisible(false);
      await Promise.all([
        fetchShared(page, keyword),
        fetchPasses(passPage, passKeyword),
      ]);
    } catch (error) {
      showError(error);
    } finally {
      setPassSubmitting(false);
    }
  };

  const confirmRevoke = async () => {
    if (!revokeTarget) return;
    setRevokeLoading(true);
    try {
      const response = await API.delete(
        `/api/risk/session/passes/${revokeTarget.id}`,
      );
      if (!response.data.success) {
        showError(response.data.message);
        return;
      }
      showSuccess(t('Pass revoked'));
      setRevokeTarget(null);
      await Promise.all([
        fetchShared(page, keyword),
        fetchPasses(passPage, passKeyword),
      ]);
    } catch (error) {
      showError(error);
    } finally {
      setRevokeLoading(false);
    }
  };

  const labelTags = (values, render) => (
    <Space wrap>
      {(values || []).slice(0, 3).map((value, index) => (
        <Tag key={index}>{render(value)}</Tag>
      ))}
      {(values || []).length > 3 && <Tag>+{values.length - 3}</Tag>}
    </Space>
  );

  const renderUserTag = (user, newSet) => {
    const isNew = !user.disabled && newSet.has(user.user_id);
    const color = user.disabled ? 'grey' : isNew ? 'red' : undefined;
    return (
      <Tag key={user.user_id} color={color}>
        #{user.user_id} {user.username}
        {user.disabled ? ` (${t('Disabled')})` : ''}
        {isNew ? ` (${t('New')})` : ''}
      </Tag>
    );
  };

  const columns = [
    {
      title: kind === 'all' ? t('Identifier') : filterKindLabel(kind),
      dataIndex: 'identifier',
      width: 280,
      render: (value, record) => (
        <div className='min-w-0'>
          <Space wrap spacing={4} className='mb-1'>
            <Tag color='blue'>{itemKindLabel(record.kind)}</Tag>
            {record.new_user_ids?.length ? (
              <Tag color='red'>
                {t('New Accounts')}: {record.new_user_ids.length}
              </Tag>
            ) : record.pass_info ? (
              <Tag color='green'>{t('Passed')}</Tag>
            ) : null}
          </Space>
          <Typography.Text
            style={{ maxWidth: 250 }}
            ellipsis={{ showTooltip: true }}
            copyable
          >
            {value}
          </Typography.Text>
          <div className='mt-1'>{labelTags(record.sources, (v) => v)}</div>
        </div>
      ),
    },
    {
      title: t('Related Accounts'),
      dataIndex: 'users',
      width: 260,
      render: (values, record) => {
        const newSet = new Set(record.new_user_ids || []);
        const list = values || [];
        return (
          <Space wrap>
            {list.slice(0, 3).map((user) => renderUserTag(user, newSet))}
            {list.length > 3 && <Tag>+{list.length - 3}</Tag>}
          </Space>
        );
      },
    },
    {
      title: t('Related Tokens'),
      dataIndex: 'tokens',
      width: 220,
      render: (values) =>
        labelTags(values, (token) => `#${token.token_id} ${token.token_name}`),
    },
    { title: t('Users'), dataIndex: 'user_count', width: 80 },
    { title: t('Requests'), dataIndex: 'request_count', width: 90 },
    { title: t('Errors'), dataIndex: 'error_count', width: 80 },
    {
      title: t('Last Seen'),
      dataIndex: 'last_seen_at',
      width: 165,
      render: (value) => (value ? timestamp2string(value) : '-'),
    },
    {
      title: t('Actions'),
      width: 175,
      render: (_, record) => (
        <Space>
          <Button
            size='small'
            icon={<CheckCircle2 size={15} />}
            onClick={() => openPassModalFromItem(record)}
          >
            {t('Pass')}
          </Button>
          <Button
            size='small'
            icon={<Eye size={15} />}
            onClick={() => openReview(record)}
          >
            {t('Review')}
          </Button>
        </Space>
      ),
    },
  ];

  const mobileColumns = [
    {
      key: 'mobile-summary',
      title: null,
      render: (_, record) => {
        const newSet = new Set(record.new_user_ids || []);
        return (
          <div className='flex w-full min-w-0 flex-col gap-3'>
            <div className='min-w-0'>
              <Space wrap spacing={4}>
                <Tag color='blue'>{itemKindLabel(record.kind)}</Tag>
                {record.new_user_ids?.length ? (
                  <Tag color='red'>
                    {t('New Accounts')}: {record.new_user_ids.length}
                  </Tag>
                ) : record.pass_info ? (
                  <Tag color='green'>{t('Passed')}</Tag>
                ) : null}
              </Space>
              <div className='mt-1 break-all font-mono text-sm'>
                {record.identifier}
              </div>
            </div>
            <div className='flex min-w-0 flex-wrap gap-1.5'>
              {(record.users || []).map((user) => renderUserTag(user, newSet))}
            </div>
            <div className='flex min-w-0 items-start justify-between gap-3 text-sm'>
              <Text type='tertiary'>{t('Requests')}</Text>
              <span>
                {record.request_count} ({t('Errors')}: {record.error_count})
              </span>
            </div>
            <div className='flex min-w-0 items-start justify-between gap-3 text-sm'>
              <Text type='tertiary'>{t('Last Seen')}</Text>
              <span>{timestamp2string(record.last_seen_at)}</span>
            </div>
            <div className='grid grid-cols-2 gap-2'>
              <Button
                block
                icon={<CheckCircle2 size={16} />}
                onClick={() => openPassModalFromItem(record)}
              >
                {t('Pass')}
              </Button>
              <Button
                block
                icon={<Eye size={16} />}
                onClick={() => openReview(record)}
              >
                {t('Review')}
              </Button>
            </div>
          </div>
        );
      },
    },
  ];

  const passColumns = [
    {
      title: t('Identifier'),
      dataIndex: 'identifier',
      width: 280,
      render: (value, record) => (
        <div className='min-w-0'>
          <div className='mb-1'>
            <Tag color='blue'>{itemKindLabel(record.kind)}</Tag>
          </div>
          <Typography.Text
            style={{ maxWidth: 250 }}
            ellipsis={{ showTooltip: true }}
            copyable
          >
            {value}
          </Typography.Text>
        </div>
      ),
    },
    {
      title: t('Pass Policy'),
      dataIndex: 'retrigger_on_new_user',
      width: 220,
      render: (value, record) => (
        <div className='min-w-0'>
          <Tag color={value ? 'orange' : 'green'}>
            {value ? t('Retrigger on New User') : t('Whole Key')}
          </Tag>
          {record.approved_user_ids?.length > 0 && (
            <div className='mt-1 text-xs text-semi-color-text-2'>
              {t('Approved Accounts')}:{' '}
              {record.approved_user_ids.map((id) => `#${id}`).join(', ')}
            </div>
          )}
        </div>
      ),
    },
    {
      title: t('Note'),
      dataIndex: 'note',
      width: 240,
      render: (value) => value || '-',
    },
    {
      title: t('Operator'),
      dataIndex: 'operator_id',
      width: 150,
      render: (value, record) =>
        record.operator_username
          ? `#${value} ${record.operator_username}`
          : `#${value}`,
    },
    {
      title: t('Updated At'),
      dataIndex: 'updated_at',
      width: 170,
      render: (value) => (value ? timestamp2string(value) : '-'),
    },
    {
      title: t('Actions'),
      width: 110,
      render: (_, record) => (
        <Button
          size='small'
          type='danger'
          theme='light'
          icon={<RotateCcw size={15} />}
          onClick={() => setRevokeTarget(record)}
        >
          {t('Revoke')}
        </Button>
      ),
    },
  ];

  const passMobileColumns = [
    {
      key: 'mobile-pass-summary',
      title: null,
      render: (_, record) => (
        <div className='flex w-full min-w-0 flex-col gap-2.5'>
          <Space wrap spacing={4}>
            <Tag color='blue'>{itemKindLabel(record.kind)}</Tag>
            <Tag color={record.retrigger_on_new_user ? 'orange' : 'green'}>
              {record.retrigger_on_new_user
                ? t('Retrigger on New User')
                : t('Whole Key')}
            </Tag>
          </Space>
          <div className='break-all font-mono text-sm'>{record.identifier}</div>
          {record.note ? (
            <div className='text-sm text-semi-color-text-1'>{record.note}</div>
          ) : null}
          <div className='flex items-center justify-between text-xs text-semi-color-text-2'>
            <span>{t('Operator')}</span>
            <span>
              {record.operator_username
                ? `#${record.operator_id} ${record.operator_username}`
                : `#${record.operator_id}`}
            </span>
          </div>
          <div className='flex items-center justify-between text-xs text-semi-color-text-2'>
            <span>{t('Updated At')}</span>
            <span>{timestamp2string(record.updated_at)}</span>
          </div>
          <Button
            block
            type='danger'
            theme='light'
            icon={<RotateCcw size={15} />}
            onClick={() => setRevokeTarget(record)}
          >
            {t('Revoke')}
          </Button>
        </div>
      ),
    },
  ];

  return (
    <div className='flex min-w-0 flex-col gap-4'>
      <Card className='min-w-0' bodyStyle={{ padding: 16 }}>
        <Space wrap>
          <Text strong>{t('Record Session Identifiers')}</Text>
          <Switch
            aria-label={t('Record Session Identifiers')}
            checked={recordingEnabled}
            loading={recordingLoading}
            onChange={toggleRecording}
          />
          <Text type='tertiary'>
            {recordingEnabled
              ? t('Recording enabled')
              : t('Recording disabled')}
          </Text>
        </Space>
        <div className='mt-2 text-semi-color-text-2'>
          {t(
            'When enabled, session IDs and cache affinity identifiers from original client requests are recorded in logs for shared-session risk analysis. Existing logs are not backfilled.',
          )}
        </div>
      </Card>

      <Tabs activeKey={activeTab} onChange={setActiveTab} type='line'>
        <TabPane tab={t('Shared Identifiers')} itemKey='shared'>
          <div className='mt-3 flex min-w-0 flex-col gap-4'>
            <Card className='min-w-0' bodyStyle={{ padding: 16 }}>
              <div className='flex min-w-0 flex-col gap-3'>
                <div className='flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center'>
                  <Select
                    value={kind}
                    onChange={changeKind}
                    style={{ width: isMobile ? '100%' : 160 }}
                    optionList={KINDS.map((value) => ({
                      value,
                      label: filterKindLabel(value),
                    }))}
                  />
                  <DatePicker
                    type='dateTimeRange'
                    value={dateRange}
                    onChange={changeDateRange}
                    placeholder={[t('开始时间'), t('结束时间')]}
                    showClear
                    style={{ width: isMobile ? '100%' : 360 }}
                    presets={DATE_RANGE_PRESETS.map((preset) => ({
                      text: t(preset.text),
                      start: preset.start(),
                      end: preset.end(),
                    }))}
                  />
                  <Input
                    className='min-w-0 flex-1 sm:max-w-[360px]'
                    prefix={<Search size={16} />}
                    value={keywordInput}
                    onChange={setKeywordInput}
                    onEnterPress={applySearch}
                    placeholder={t('Search identifier, account, token, or IP')}
                    style={{ width: '100%' }}
                  />
                  <Button
                    type='primary'
                    className='w-full sm:w-auto'
                    onClick={applySearch}
                  >
                    {t('Search')}
                  </Button>
                </div>
                <Space wrap spacing={16}>
                  <Checkbox
                    checked={includeDisabled}
                    onChange={(event) =>
                      changeIncludeDisabled(event.target.checked)
                    }
                  >
                    {t('Include disabled accounts')}
                  </Checkbox>
                  <Checkbox
                    checked={includePassed}
                    onChange={(event) =>
                      changeIncludePassed(event.target.checked)
                    }
                  >
                    {t('Include passed identifiers')}
                  </Checkbox>
                </Space>
              </div>
            </Card>

            <Card className='min-w-0 overflow-hidden'>
              <CardTable
                columns={isMobile ? mobileColumns : columns}
                dataSource={items}
                loading={loading}
                rowKey={(record) => `${record.kind}:${record.identifier}`}
                scroll={{ x: 'max-content' }}
                pagination={{
                  currentPage: page,
                  pageSize: PAGE_SIZE,
                  total,
                  onChange: (nextPage) => fetchShared(nextPage, keyword),
                }}
              />
            </Card>
          </div>
        </TabPane>

        <TabPane
          tab={
            passTotal > 0
              ? `${t('Passed Identifiers')} (${passTotal})`
              : t('Passed Identifiers')
          }
          itemKey='passes'
        >
          <div className='mt-3 flex min-w-0 flex-col gap-4'>
            <Card className='min-w-0' bodyStyle={{ padding: 16 }}>
              <div className='flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center sm:justify-between'>
                <div className='flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-center'>
                  <Input
                    className='min-w-0 flex-1 sm:max-w-[360px]'
                    prefix={<Search size={16} />}
                    value={passKeywordInput}
                    onChange={setPassKeywordInput}
                    onEnterPress={applyPassSearch}
                    placeholder={t('Search identifier or note')}
                    style={{ width: '100%' }}
                  />
                  <Button
                    className='w-full sm:w-auto'
                    onClick={applyPassSearch}
                  >
                    {t('Search')}
                  </Button>
                </div>
                <Button
                  type='primary'
                  icon={<Plus size={16} />}
                  className='w-full sm:w-auto'
                  onClick={openManualPassModal}
                >
                  {t('Add Passed Identifier')}
                </Button>
              </div>
            </Card>

            <Card className='min-w-0 overflow-hidden'>
              <CardTable
                columns={isMobile ? passMobileColumns : passColumns}
                dataSource={passes}
                loading={passesLoading}
                rowKey='id'
                scroll={{ x: 'max-content' }}
                pagination={{
                  currentPage: passPage,
                  pageSize: PAGE_SIZE,
                  total: passTotal,
                  onChange: (nextPage) => fetchPasses(nextPage, passKeyword),
                }}
              />
            </Card>
          </div>
        </TabPane>
      </Tabs>

      <Modal
        title={t('Shared Identifier Review')}
        visible={selectedItem !== null}
        onCancel={closeReview}
        footer={
          <div className='flex w-full flex-col-reverse gap-2 sm:flex-row sm:justify-end'>
            <Button
              block={isMobile}
              disabled={banLoading}
              onClick={closeReview}
            >
              {t('Cancel')}
            </Button>
            <Button
              block={isMobile}
              icon={<CheckCircle2 size={16} />}
              disabled={banLoading || !selectedItem}
              onClick={() => {
                const item = selectedItem;
                setSelectedItem(null);
                if (item) openPassModalFromItem(item);
              }}
            >
              {t('Pass Identifier')}
            </Button>
            <Button
              block={isMobile}
              type='danger'
              icon={<Ban size={16} />}
              loading={banLoading}
              disabled={!selectedUserIds.length || !banReason.trim()}
              onClick={confirmBan}
            >
              {t('Ban Selected Users', { count: selectedUserIds.length })}
            </Button>
          </div>
        }
        width={920}
        fullScreen={isMobile}
        footerFill={isMobile}
        style={isMobile ? undefined : { maxWidth: 'calc(100vw - 24px)' }}
        bodyStyle={{
          overflowX: 'hidden',
          overflowY: isMobile ? 'auto' : undefined,
          padding: isMobile ? '12px 16px' : undefined,
        }}
      >
        {selectedItem ? (
          <div className='flex min-w-0 flex-col gap-5 overflow-x-hidden pr-1 sm:max-h-[70vh] sm:overflow-y-auto sm:pr-2'>
            <div className='flex min-w-0 flex-wrap items-center gap-2'>
              <Tag color='blue'>{itemKindLabel(selectedItem.kind)}</Tag>
              <Tag color='red'>
                {t('Users')}: {selectedItem.user_count}
              </Tag>
              <Text copyable className='break-all'>
                {selectedItem.identifier}
              </Text>
            </div>

            {selectedItem.pass_info ? (
              <Banner
                type={selectedItem.new_user_ids?.length ? 'warning' : 'info'}
                closeIcon={null}
                description={
                  <div>
                    <div>
                      {selectedItem.new_user_ids?.length
                        ? t(
                            'New accounts appeared outside the approved list. You can ban the new accounts or update the pass.',
                          )
                        : t(
                            'This identifier is currently passed. Revoke the pass before banning protected accounts.',
                          )}
                    </div>
                    {selectedItem.pass_info.note ? (
                      <div className='mt-1 text-xs'>
                        {t('Note')}: {selectedItem.pass_info.note}
                      </div>
                    ) : null}
                  </div>
                }
              />
            ) : null}

            <div>
              <Title heading={5} className='mb-3'>
                {t('Related Accounts')}
              </Title>
              <div className='flex flex-col gap-2'>
                {(selectedItem.users || []).map((user) => {
                  const isNew = (selectedItem.new_user_ids || []).includes(
                    user.user_id,
                  );
                  return (
                    <div
                      key={user.user_id}
                      className='flex min-w-0 items-center gap-3 rounded-md border border-solid p-3'
                      style={{ borderColor: 'var(--semi-color-border)' }}
                    >
                      <Checkbox
                        disabled={Boolean(user.disabled)}
                        checked={
                          !user.disabled &&
                          selectedUserIds.includes(user.user_id)
                        }
                        onChange={(event) =>
                          toggleUser(user.user_id, event.target.checked)
                        }
                      />
                      <Text
                        strong
                        className='flex-1'
                        style={{ wordBreak: 'break-all' }}
                      >
                        #{user.user_id} {user.username}
                      </Text>
                      {user.disabled ? (
                        <Tag color='grey'>{t('Disabled')}</Tag>
                      ) : null}
                      {!user.disabled && isNew ? (
                        <Tag color='red'>{t('New')}</Tag>
                      ) : null}
                      <Text type='tertiary'>
                        {t('Requests')}: {user.request_count}
                      </Text>
                    </div>
                  );
                })}
              </div>
            </div>

            <div>
              <Title heading={5} className='mb-3'>
                {t('Related Tokens')}
              </Title>
              <Space wrap>
                {(selectedItem.tokens || []).map((token) => (
                  <Tag key={token.token_id}>
                    #{token.token_id} {token.token_name} ({token.username})
                  </Tag>
                ))}
              </Space>
            </div>

            <div className='grid grid-cols-1 gap-3 md:grid-cols-2'>
              <div className='min-w-0'>
                <Text type='tertiary' size='small'>
                  {t('IP Addresses')}
                </Text>
                <div
                  style={{ wordBreak: 'break-all', fontFamily: 'monospace' }}
                >
                  {(selectedItem.ips || []).join(', ') || '-'}
                </div>
              </div>
              <div className='min-w-0'>
                <Text type='tertiary' size='small'>
                  {t('Observed At')}
                </Text>
                <div>
                  {timestamp2string(selectedItem.first_seen_at)} -{' '}
                  {timestamp2string(selectedItem.last_seen_at)}
                </div>
              </div>
            </div>

            <div className='flex min-w-0 flex-col gap-1.5'>
              <Text type='tertiary'>{t('Ban Reason')}</Text>
              <Input
                value={banReason}
                maxLength={5000}
                onChange={setBanReason}
              />
            </div>
            <div className='flex min-w-0 flex-col gap-1.5'>
              <Text type='tertiary'>{t('Ban Duration')}</Text>
              <Select
                value={banDuration}
                onChange={setBanDuration}
                style={{ width: '100%' }}
                optionList={[
                  { value: 0, label: t('Permanent Ban') },
                  { value: 1440, label: t('1 Day') },
                  { value: 10080, label: t('7 Days') },
                  { value: 43200, label: t('30 Days') },
                ]}
              />
            </div>
          </div>
        ) : null}
      </Modal>

      <Modal
        title={
          passIdentifierReadOnly
            ? t('Pass Identifier')
            : t('Add Passed Identifier')
        }
        visible={passModalVisible}
        onCancel={() => {
          if (!passSubmitting) setPassModalVisible(false);
        }}
        onOk={submitPass}
        okText={t('Confirm')}
        cancelText={t('Cancel')}
        confirmLoading={passSubmitting}
        okButtonProps={{ disabled: !passIdentifier.trim() }}
        width={560}
      >
        <div className='flex flex-col gap-4'>
          <div className='flex flex-col gap-1.5'>
            <Text type='tertiary'>{t('Identifier')}</Text>
            <Input
              value={passIdentifier}
              disabled={passIdentifierReadOnly}
              onChange={setPassIdentifier}
              placeholder={t('Enter session ID or cache key')}
            />
          </div>
          <div className='flex flex-col gap-1.5'>
            <Text type='tertiary'>{t('Identifier Type')}</Text>
            <Select
              value={passKind}
              onChange={(value) => setPassKind(normalizeKind(value))}
              style={{ width: '100%' }}
              optionList={[
                { value: 'all', label: t('Session + Cache') },
                { value: 'session', label: t('Session ID') },
                { value: 'cache', label: t('Cache Key') },
              ]}
            />
          </div>
          <Checkbox
            checked={passRetrigger}
            onChange={(event) => setPassRetrigger(event.target.checked)}
          >
            {t('Retrigger when new accounts appear')}
          </Checkbox>
          {passRetrigger ? (
            <div className='flex flex-col gap-1.5'>
              <Text type='tertiary'>{t('Approved Accounts')}</Text>
              <Input
                value={passUserIdsText}
                onChange={setPassUserIdsText}
                placeholder={t('Approved user IDs (optional, comma-separated)')}
              />
            </div>
          ) : null}
          <div className='flex flex-col gap-1.5'>
            <Text type='tertiary'>{t('Note')}</Text>
            <TextArea
              value={passNote}
              maxCount={1000}
              onChange={setPassNote}
              placeholder={t(
                'Optional note explaining why this identifier is safe',
              )}
            />
          </div>
        </div>
      </Modal>

      <Modal
        title={t('Revoke Pass')}
        visible={revokeTarget !== null}
        onCancel={() => {
          if (!revokeLoading) setRevokeTarget(null);
        }}
        onOk={confirmRevoke}
        okText={t('Revoke')}
        cancelText={t('Cancel')}
        okType='danger'
        confirmLoading={revokeLoading}
        width={480}
      >
        <div className='flex flex-col gap-3'>
          <div>{t('Confirm revoking pass for this identifier?')}</div>
          {revokeTarget ? (
            <div className='rounded-md bg-semi-color-fill-0 px-3 py-2 font-mono text-xs break-all'>
              {revokeTarget.identifier}
            </div>
          ) : null}
        </div>
      </Modal>
    </div>
  );
};

export default SessionRiskTab;
