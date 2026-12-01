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

import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Button,
  Card,
  Form,
  InputNumber,
  Space,
  Switch,
  TextArea,
  Typography,
} from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { API, showError, showSuccess } from '../../helpers';
import RiskWhitelistGroupsField from './RiskWhitelistGroupsField';

const { Title } = Typography;

const defaultConfig = {
  enabled: false,
  dry_run: true,
  window_seconds: 60,
  distinct_model_count: 5,
  ban_dimension: 'ip',
  first_ip_ban_minutes: 10,
  second_ip_ban_minutes: 60,
  permanent_offense_count: 3,
  offense_dedupe_seconds: 60,
  whitelist_user_ids: '',
  whitelist_groups: [],
  user_ban_reason: '',
  notify_user_enabled: true,
  notify_admin_enabled: true,
  appeal_hint: '',
  tiny_request_enabled: false,
  tiny_max_prompt_tokens: 200,
  tiny_repeat_count: 8,
  tiny_max_shape_count: 3,
  slow_scan_enabled: false,
  slow_scan_window_seconds: 3600,
  slow_scan_distinct_model_count: 20,
  scan_excluded_token_groups: [],
  slow_scan_excluded_token_groups: [],
  tiny_excluded_token_groups: [],
};

const ProbeGuardTab = () => {
  const { t } = useTranslation();
  const [config, setConfig] = useState(defaultConfig);
  const [saving, setSaving] = useState(false);
  const [banDimension, setBanDimension] = useState('ip');
  const formApiRef = useRef(null);

  const normalizeConfig = useCallback((data) => {
    return {
      ...data,
      ban_dimension: data.ban_dimension || 'ip',
      whitelist_groups: data.whitelist_groups || [],
      tiny_request_enabled: data.tiny_request_enabled ?? false,
      tiny_max_prompt_tokens: data.tiny_max_prompt_tokens ?? 200,
      tiny_repeat_count: data.tiny_repeat_count ?? 8,
      tiny_max_shape_count: data.tiny_max_shape_count ?? 3,
      slow_scan_enabled: data.slow_scan_enabled ?? false,
      slow_scan_window_seconds: data.slow_scan_window_seconds ?? 3600,
      slow_scan_distinct_model_count: data.slow_scan_distinct_model_count ?? 20,
      scan_excluded_token_groups: data.scan_excluded_token_groups ?? [],
      slow_scan_excluded_token_groups:
        data.slow_scan_excluded_token_groups ?? [],
      tiny_excluded_token_groups: data.tiny_excluded_token_groups ?? [],
    };
  }, []);

  const fetchConfig = useCallback(async () => {
    try {
      const res = await API.get('/api/risk/probe-guard/config');
      if (res.data.success) {
        const nextConfig = normalizeConfig(res.data.data);
        setConfig(nextConfig);
        setBanDimension(nextConfig.ban_dimension);
        formApiRef.current?.setValues(nextConfig);
      }
    } catch (err) {
      showError(err);
    }
  }, [normalizeConfig]);

  useEffect(() => {
    fetchConfig();
  }, [fetchConfig]);

  const handleSave = async (values) => {
    setSaving(true);
    try {
      const res = await API.put('/api/risk/probe-guard/config', values);
      if (res.data.success) {
        const nextConfig = normalizeConfig(res.data.data);
        setConfig(nextConfig);
        setBanDimension(nextConfig.ban_dimension);
        formApiRef.current?.setValues(nextConfig);
        showSuccess(t('保存成功'));
      } else {
        showError(res.data.message);
      }
    } catch (err) {
      showError(err);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className='flex flex-col gap-4'>
      <Card>
        <Title heading={5} className='mb-4'>
          {t('探针防护配置')}
        </Title>
        <Form
          getFormApi={(api) => (formApiRef.current = api)}
          initValues={config}
          onSubmit={handleSave}
          labelPosition='left'
          labelAlign='right'
          labelWidth={180}
        >
          <Form.Switch field='enabled' label={t('启用')} />
          <Form.Switch field='dry_run' label={t('仅记录（不实际封禁）')} />
          <Form.InputNumber
            inputMode='numeric'
            field='window_seconds'
            label={t('窗口时间（秒）')}
            min={1}
            max={3600}
            step={1}
          />
          <Form.InputNumber
            inputMode='numeric'
            field='distinct_model_count'
            label={t('触发模型数')}
            min={2}
            max={100}
            step={1}
          />
          <Form.Select
            field='ban_dimension'
            label={t('封禁维度')}
            optionList={[
              { value: 'ip', label: t('IP') },
              { value: 'user', label: t('用户') },
              { value: 'both', label: t('同时封禁IP和用户') },
            ]}
            onChange={setBanDimension}
          />
          <Form.InputNumber
            inputMode='numeric'
            field='first_ip_ban_minutes'
            label={t('首次封禁时长（分钟）')}
            min={1}
            max={525600}
            step={1}
          />
          <Form.InputNumber
            inputMode='numeric'
            field='second_ip_ban_minutes'
            label={t('再次封禁时长（分钟）')}
            min={1}
            max={525600}
            step={1}
          />
          <Form.InputNumber
            inputMode='numeric'
            field='permanent_offense_count'
            label={t('永久封禁违规次数')}
            min={1}
            max={100}
            step={1}
          />
          <Form.InputNumber
            inputMode='numeric'
            field='offense_dedupe_seconds'
            label={t('违规去重时间（秒）')}
            min={0}
            max={3600}
            step={1}
          />
          <RiskWhitelistGroupsField
            field='scan_excluded_token_groups'
            label={t('扫描规则排除的令牌分组')}
            placeholder={t('请选择要排除的令牌分组')}
            selectedGroups={config.scan_excluded_token_groups}
          />
          <Form.Switch
            field='tiny_request_enabled'
            label={t('重复小请求检测')}
          />
          <Form.InputNumber
            inputMode='numeric'
            field='tiny_max_prompt_tokens'
            label={t('小请求最大输入Token数')}
            min={1}
            max={2000}
            step={1}
          />
          <Form.InputNumber
            inputMode='numeric'
            field='tiny_repeat_count'
            label={t('小请求重复次数阈值')}
            min={2}
            max={200}
            step={1}
          />
          <Form.InputNumber
            inputMode='numeric'
            field='tiny_max_shape_count'
            label={t('小请求最大形状数')}
            min={1}
            max={50}
            step={1}
          />
          <RiskWhitelistGroupsField
            field='tiny_excluded_token_groups'
            label={t('小请求排除的令牌分组')}
            placeholder={t('请选择要排除的令牌分组')}
            selectedGroups={config.tiny_excluded_token_groups}
          />
          <Form.Switch field='slow_scan_enabled' label={t('低速扫描检测')} />
          <Form.InputNumber
            inputMode='numeric'
            field='slow_scan_window_seconds'
            label={t('低速扫描窗口（秒）')}
            min={60}
            max={86400}
            step={1}
          />
          <Form.InputNumber
            inputMode='numeric'
            field='slow_scan_distinct_model_count'
            label={t('低速扫描模型数阈值')}
            min={2}
            max={500}
            step={1}
          />
          <RiskWhitelistGroupsField
            field='slow_scan_excluded_token_groups'
            label={t('低速扫描排除的令牌分组')}
            placeholder={t('请选择要排除的令牌分组')}
            selectedGroups={config.slow_scan_excluded_token_groups}
          />
          <Form.Input
            field='whitelist_user_ids'
            label={t('白名单用户ID（逗号分隔）')}
          />
          <RiskWhitelistGroupsField selectedGroups={config.whitelist_groups} />
          {banDimension !== 'ip' && (
            <>
              <Form.Input field='user_ban_reason' label={t('用户封禁原因')} />
              <Form.Switch field='notify_user_enabled' label={t('通知用户')} />
            </>
          )}
          <Form.Switch field='notify_admin_enabled' label={t('通知管理员')} />
          <Form.TextArea field='appeal_hint' label={t('申诉提示')} rows={2} />
          <Form.Slot>
            <Button type='primary' htmlType='submit' loading={saving}>
              {t('保存')}
            </Button>
          </Form.Slot>
        </Form>
      </Card>
    </div>
  );
};

export default ProbeGuardTab;
