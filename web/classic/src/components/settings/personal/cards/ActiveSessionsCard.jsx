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
  Card,
  Empty,
  Popconfirm,
  Space,
  Spin,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { IconExit, IconRefresh } from '@douyinfe/semi-icons';
import { MonitorSmartphone } from 'lucide-react';
import {
  API,
  showError,
  showSuccess,
  timestamp2string,
} from '../../../../helpers';

const { Text, Title } = Typography;

const ActiveSessionsCard = ({ t, onSignOutCurrent }) => {
  const [sessions, setSessions] = useState([]);
  const [loading, setLoading] = useState(true);
  const [revokingId, setRevokingId] = useState('');
  const [revokingOthers, setRevokingOthers] = useState(false);

  const loadSessions = useCallback(async () => {
    try {
      setLoading(true);
      const res = await API.get('/api/user/sessions');
      const { success, message, data } = res.data;
      if (success && Array.isArray(data)) {
        setSessions(data);
      } else {
        showError(message || t('加载活跃会话失败'));
      }
    } catch {
      showError(t('加载活跃会话失败'));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    loadSessions();
  }, [loadSessions]);

  const handleRevokeOne = async (item) => {
    try {
      setRevokingId(item.session_id);
      const res = await API.delete(
        `/api/user/sessions/${encodeURIComponent(item.session_id)}`,
      );
      const { success, message } = res.data;
      if (success) {
        if (item.is_current && onSignOutCurrent) {
          onSignOutCurrent();
          return;
        }
        showSuccess(t('会话已下线'));
        await loadSessions();
      } else {
        showError(message || t('撤销会话失败'));
      }
    } catch {
      showError(t('撤销会话失败'));
    } finally {
      setRevokingId('');
    }
  };

  const handleRevokeOthers = async () => {
    try {
      setRevokingOthers(true);
      const res = await API.post('/api/user/sessions/revoke_others');
      const { success, message, data } = res.data;
      if (success) {
        const count = data?.revoked_count ?? 0;
        showSuccess(t('已下线 {{count}} 个其他会话', { count }));
        await loadSessions();
      } else {
        showError(message || t('下线其他会话失败'));
      }
    } catch {
      showError(t('下线其他会话失败'));
    } finally {
      setRevokingOthers(false);
    }
  };

  const otherActiveCount = sessions.filter((s) => !s.is_current).length;

  return (
    <Card
      className='!rounded-2xl shadow-sm'
      title={
        <div className='flex items-center justify-between flex-wrap gap-2'>
          <div className='flex items-center gap-2'>
            <MonitorSmartphone size={18} />
            <Title heading={5} style={{ margin: 0 }}>
              {t('活跃会话')}
            </Title>
          </div>
          <Space>
            <Button
              size='small'
              icon={<IconRefresh />}
              loading={loading}
              onClick={loadSessions}
            >
              {t('刷新')}
            </Button>
            <Popconfirm
              title={t('确认下线其他设备？')}
              content={t(
                '将立即撤销其余 {{count}} 个活跃会话，其他设备需重新登录。',
                {
                  count: otherActiveCount,
                },
              )}
              okType='danger'
              onConfirm={handleRevokeOthers}
              disabled={otherActiveCount === 0 || revokingOthers}
            >
              <Button
                size='small'
                type='danger'
                icon={<IconExit />}
                loading={revokingOthers}
                disabled={otherActiveCount === 0}
              >
                {t('下线其他设备')}
              </Button>
            </Popconfirm>
          </Space>
        </div>
      }
    >
      <Spin spinning={loading}>
        {sessions.length === 0 ? (
          <Empty description={t('暂无活跃会话')} />
        ) : (
          <div className='flex flex-col gap-3'>
            {sessions.map((item) => (
              <div
                key={item.session_id}
                className='flex flex-col sm:flex-row sm:items-center justify-between gap-3 p-3 rounded-lg border'
                style={{ borderColor: 'var(--semi-color-border)' }}
              >
                <div className='min-w-0 flex-1 flex flex-col gap-1'>
                  <Space wrap spacing='tight'>
                    <Text strong className='font-mono text-xs'>
                      {item.last_ip || item.created_ip || '-'}
                    </Text>
                    {item.is_current && (
                      <Tag color='green' size='small'>
                        {t('当前会话')}
                      </Tag>
                    )}
                    {item.login_method && (
                      <Tag color='blue' size='small'>
                        {item.login_method}
                      </Tag>
                    )}
                    {item.ip_change_count > 0 && (
                      <Tag color='amber' size='small'>
                        {t('IP 变更 {{count}} 次', {
                          count: item.ip_change_count,
                        })}
                      </Tag>
                    )}
                    {item.ua_change_count > 0 && (
                      <Tag color='amber' size='small'>
                        {t('UA 变更 {{count}} 次', {
                          count: item.ua_change_count,
                        })}
                      </Tag>
                    )}
                  </Space>
                  <Text
                    type='tertiary'
                    size='small'
                    ellipsis={{ showTooltip: true }}
                  >
                    {item.last_ua || item.created_ua || '-'}
                  </Text>
                  <Space wrap spacing='loose'>
                    <Text type='tertiary' size='small'>
                      {t('登录时间')}:{' '}
                      {item.created_at
                        ? timestamp2string(item.created_at)
                        : '-'}
                      {item.created_ip &&
                      item.last_ip &&
                      item.created_ip !== item.last_ip
                        ? ` (${item.created_ip})`
                        : ''}
                    </Text>
                    <Text type='tertiary' size='small'>
                      {t('最近活跃')}:{' '}
                      {item.last_seen_at
                        ? timestamp2string(item.last_seen_at)
                        : '-'}
                    </Text>
                  </Space>
                </div>
                <Button
                  size='small'
                  type={item.is_current ? 'danger' : 'tertiary'}
                  icon={<IconExit />}
                  loading={revokingId === item.session_id}
                  onClick={() => handleRevokeOne(item)}
                >
                  {t('下线')}
                </Button>
              </div>
            ))}
          </div>
        )}
      </Spin>
    </Card>
  );
};

export default ActiveSessionsCard;
