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
  Modal,
  Popconfirm,
  Space,
  Spin,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { IconExit, IconRefresh } from '@douyinfe/semi-icons';
import {
  API,
  showError,
  showSuccess,
  timestamp2string,
} from '../../../../helpers';

const { Text } = Typography;

const UserSessionsModal = ({ visible, onCancel, user, t }) => {
  const [sessions, setSessions] = useState([]);
  const [loading, setLoading] = useState(false);
  const [includeRevoked, setIncludeRevoked] = useState(true);
  const [revokingId, setRevokingId] = useState('');
  const [revokingAll, setRevokingAll] = useState(false);

  const loadSessions = useCallback(async () => {
    if (!user?.id) return;
    try {
      setLoading(true);
      const res = await API.get(`/api/user/${user.id}/sessions`, {
        params: { include_revoked: includeRevoked ? 'true' : 'false' },
      });
      const { success, message, data } = res.data;
      if (success && Array.isArray(data)) {
        setSessions(data);
      } else {
        showError(message || t('加载用户会话失败'));
      }
    } catch {
      showError(t('加载用户会话失败'));
    } finally {
      setLoading(false);
    }
  }, [user?.id, includeRevoked, t]);

  useEffect(() => {
    if (visible && user?.id) {
      loadSessions();
    }
  }, [visible, user?.id, loadSessions]);

  const handleRevokeOne = async (sessionId) => {
    if (!user?.id) return;
    try {
      setRevokingId(sessionId);
      const res = await API.delete(
        `/api/user/${user.id}/sessions/${encodeURIComponent(sessionId)}`,
      );
      const { success, message } = res.data;
      if (success) {
        showSuccess(t('会话已撤销'));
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

  const handleRevokeAll = async () => {
    if (!user?.id) return;
    try {
      setRevokingAll(true);
      const res = await API.post(`/api/user/${user.id}/sessions/revoke_all`);
      const { success, message, data } = res.data;
      if (success) {
        const count = data?.revoked_count ?? 0;
        showSuccess(t('已强制下线 {{count}} 个活跃会话', { count }));
        await loadSessions();
      } else {
        showError(message || t('强制下线失败'));
      }
    } catch {
      showError(t('强制下线失败'));
    } finally {
      setRevokingAll(false);
    }
  };

  const activeCount = sessions.filter((s) => s.is_active).length;

  return (
    <Modal
      title={
        user
          ? `${t('会话管理')} - ${user.username} (ID: ${user.id})`
          : t('会话管理')
      }
      visible={visible}
      onCancel={onCancel}
      footer={null}
      width={760}
      centered
    >
      <div className='flex flex-wrap items-center justify-between gap-2 mb-4'>
        <Space>
          <Button
            size='small'
            type={includeRevoked ? 'secondary' : 'tertiary'}
            onClick={() => setIncludeRevoked((prev) => !prev)}
          >
            {includeRevoked ? t('显示全部会话') : t('仅看活跃会话')}
          </Button>
          <Button
            size='small'
            icon={<IconRefresh />}
            loading={loading}
            onClick={loadSessions}
          >
            {t('刷新')}
          </Button>
        </Space>
        <Popconfirm
          title={t('确认强制下线全部会话？')}
          content={t('将立即撤销该用户的 {{count}} 个活跃会话。', {
            count: activeCount,
          })}
          okType='danger'
          onConfirm={handleRevokeAll}
          disabled={activeCount === 0 || revokingAll}
        >
          <Button
            size='small'
            type='danger'
            icon={<IconExit />}
            loading={revokingAll}
            disabled={activeCount === 0}
          >
            {t('全部强制下线')}
          </Button>
        </Popconfirm>
      </div>

      <Spin spinning={loading}>
        {sessions.length === 0 ? (
          <Empty description={t('暂无会话记录')} />
        ) : (
          <div className='flex flex-col gap-3 max-h-[60vh] overflow-y-auto pr-1'>
            {sessions.map((item) => (
              <div
                key={item.session_id}
                className='flex flex-col sm:flex-row sm:items-center justify-between gap-3 p-3 rounded-lg border'
                style={{ borderColor: 'var(--semi-color-border)' }}
              >
                <div className='min-w-0 flex-1 flex flex-col gap-1'>
                  <Space wrap spacing='tight'>
                    <Tag color={item.is_active ? 'green' : 'grey'} size='small'>
                      {item.is_active ? t('活跃') : t('已撤销')}
                    </Tag>
                    {item.login_method && (
                      <Tag color='blue' size='small'>
                        {item.login_method}
                      </Tag>
                    )}
                    <Text strong className='font-mono text-xs'>
                      {item.last_ip || item.created_ip || '-'}
                    </Text>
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
                    {item.revoked_at > 0 && (
                      <Text type='tertiary' size='small'>
                        {t('撤销时间')}: {timestamp2string(item.revoked_at)}
                        {item.revoked_reason ? ` (${item.revoked_reason})` : ''}
                      </Text>
                    )}
                  </Space>
                </div>
                {item.is_active && (
                  <Button
                    size='small'
                    type='danger'
                    icon={<IconExit />}
                    loading={revokingId === item.session_id}
                    onClick={() => handleRevokeOne(item.session_id)}
                  >
                    {t('下线')}
                  </Button>
                )}
              </div>
            ))}
          </div>
        )}
      </Spin>
    </Modal>
  );
};

export default UserSessionsModal;
