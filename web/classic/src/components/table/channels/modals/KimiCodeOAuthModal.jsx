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
  Banner,
  Button,
  Modal,
  Radio,
  RadioGroup,
  Space,
  Spin,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { API, showSuccess } from '../../../../helpers';

const { Text } = Typography;

const DEFAULT_POLL_INTERVAL_MS = 5000;
const DEFAULT_EXPIRES_IN_SECONDS = 1800;

export const kimiCodeRegionFromBaseUrl = (baseUrl) =>
  String(baseUrl || '')
    .toLowerCase()
    .includes('kimi.ai')
    ? 'global'
    : 'cn';

// Kimi Code 设备码登录弹窗：传 channelId 时由后端直接写入渠道，否则返回 key 给表单。
const KimiCodeOAuthModal = ({
  visible,
  onCancel,
  onSuccess,
  channelId,
  initialRegion,
}) => {
  const { t } = useTranslation();
  const isChannelMode = Boolean(channelId && Number(channelId) > 0);
  const [region, setRegion] = useState('cn');
  const [phase, setPhase] = useState('idle');
  const [userCode, setUserCode] = useState('');
  const [verificationUrl, setVerificationUrl] = useState('');
  const [verificationUrlComplete, setVerificationUrlComplete] = useState('');
  const [failure, setFailure] = useState('');
  const [result, setResult] = useState(null);

  const pollTimerRef = useRef(null);
  const intervalMsRef = useRef(DEFAULT_POLL_INTERVAL_MS);
  const deadlineRef = useRef(0);
  const generationRef = useRef(0);
  const closedRef = useRef(true);
  const startingRef = useRef(false);
  const onSuccessRef = useRef(onSuccess);
  const onCancelRef = useRef(onCancel);
  const initialRegionRef = useRef(initialRegion);
  const tRef = useRef(t);

  useEffect(() => {
    onSuccessRef.current = onSuccess;
  }, [onSuccess]);

  useEffect(() => {
    onCancelRef.current = onCancel;
  }, [onCancel]);

  useEffect(() => {
    initialRegionRef.current = initialRegion;
  }, [initialRegion]);

  useEffect(() => {
    tRef.current = t;
  }, [t]);

  const clearPollTimer = useCallback(() => {
    if (pollTimerRef.current) {
      clearTimeout(pollTimerRef.current);
      pollTimerRef.current = null;
    }
  }, []);

  const schedulePoll = useCallback(
    (generation) => {
      clearPollTimer();
      pollTimerRef.current = setTimeout(async () => {
        if (closedRef.current || generation !== generationRef.current) return;

        const markExpired = () => {
          clearPollTimer();
          setPhase('failed');
          setFailure(tRef.current('授权流程已过期，请重试'));
        };

        if (Date.now() >= deadlineRef.current) {
          markExpired();
          return;
        }

        try {
          const res = await API.post(
            isChannelMode
              ? `/api/channel/${channelId}/kimicode/oauth/poll`
              : '/api/channel/kimicode/oauth/poll',
            {},
            { skipErrorHandler: true },
          );
          if (closedRef.current || generation !== generationRef.current) {
            return;
          }

          const data = res?.data?.data;
          if (!res?.data?.success) {
            if (Date.now() >= deadlineRef.current) {
              markExpired();
              return;
            }
            schedulePoll(generation);
            return;
          }

          if (data?.status === 'ready') {
            clearPollTimer();
            setPhase('ready');
            setResult(data || null);
            showSuccess(
              isChannelMode
                ? tRef.current('授权成功，渠道密钥已更新')
                : tRef.current('凭证已生成'),
            );
            Promise.resolve()
              .then(() =>
                onSuccessRef.current?.(
                  isChannelMode ? '' : data?.key || '',
                  data || {},
                ),
              )
              .catch(() => {});
            return;
          }

          if (data?.status === 'denied') {
            clearPollTimer();
            setPhase('failed');
            setFailure(tRef.current('授权被拒绝'));
            return;
          }

          if (data?.status === 'expired') {
            markExpired();
            return;
          }

          const nextInterval = Number(data?.interval_ms);
          if (Number.isFinite(nextInterval) && nextInterval > 0) {
            intervalMsRef.current = Math.max(nextInterval, 1000);
          }
          if (Date.now() >= deadlineRef.current) {
            markExpired();
            return;
          }
          schedulePoll(generation);
        } catch {
          if (closedRef.current || generation !== generationRef.current) {
            return;
          }
          if (Date.now() >= deadlineRef.current) {
            markExpired();
            return;
          }
          schedulePoll(generation);
        }
      }, intervalMsRef.current);
    },
    [channelId, clearPollTimer, isChannelMode],
  );

  const startFlow = useCallback(async () => {
    if (startingRef.current || closedRef.current) return;
    startingRef.current = true;
    const generation = ++generationRef.current;
    clearPollTimer();
    intervalMsRef.current = DEFAULT_POLL_INTERVAL_MS;
    deadlineRef.current = 0;
    setFailure('');
    setResult(null);
    setUserCode('');
    setVerificationUrl('');
    setVerificationUrlComplete('');
    setPhase('starting');

    try {
      const res = await API.post(
        isChannelMode
          ? `/api/channel/${channelId}/kimicode/oauth/start`
          : '/api/channel/kimicode/oauth/start',
        { region },
        { skipErrorHandler: true },
      );
      if (closedRef.current || generation !== generationRef.current) return;
      const data = res?.data?.data;
      if (!res?.data?.success || !data?.user_code) {
        throw new Error(res?.data?.message || tRef.current('发起授权失败'));
      }
      setUserCode(data.user_code);
      setVerificationUrl(data.verification_url || '');
      setVerificationUrlComplete(data.verification_url_complete || '');
      const interval = Number(data.interval_ms);
      intervalMsRef.current =
        Number.isFinite(interval) && interval >= 1000
          ? interval
          : DEFAULT_POLL_INTERVAL_MS;
      deadlineRef.current =
        Date.now() +
        Math.max(Number(data.expires_in) || DEFAULT_EXPIRES_IN_SECONDS, 60) *
          1000;
      setPhase('authorizing');
      schedulePoll(generation);
    } catch (error) {
      if (closedRef.current || generation !== generationRef.current) return;
      setPhase('failed');
      setFailure(error?.message || tRef.current('发起授权失败'));
    } finally {
      if (generation === generationRef.current) {
        startingRef.current = false;
      }
    }
  }, [channelId, clearPollTimer, isChannelMode, region, schedulePoll]);

  useEffect(() => {
    clearPollTimer();
    closedRef.current = !visible;
    generationRef.current += 1;
    startingRef.current = false;
    intervalMsRef.current = DEFAULT_POLL_INTERVAL_MS;
    deadlineRef.current = 0;
    setRegion(initialRegionRef.current === 'global' ? 'global' : 'cn');
    setPhase('idle');
    setUserCode('');
    setVerificationUrl('');
    setVerificationUrlComplete('');
    setFailure('');
    setResult(null);

    return () => {
      closedRef.current = true;
      generationRef.current += 1;
      clearPollTimer();
    };
  }, [visible, clearPollTimer]);

  const handleClose = () => {
    closedRef.current = true;
    generationRef.current += 1;
    clearPollTimer();
    onCancelRef.current?.();
  };

  return (
    <Modal
      title={t('Kimi Code OAuth 登录')}
      visible={visible}
      onCancel={handleClose}
      maskClosable={false}
      closeOnEsc
      width={560}
      footer={
        <Space>
          <Button theme='borderless' onClick={handleClose}>
            {phase === 'ready' ? t('关闭') : t('取消')}
          </Button>
          {(phase === 'idle' || phase === 'failed') && (
            <Button theme='solid' type='primary' onClick={startFlow}>
              {phase === 'failed' ? t('重试') : t('开始授权')}
            </Button>
          )}
        </Space>
      }
    >
      <Space vertical spacing='tight' style={{ width: '100%' }}>
        <Banner
          type='info'
          description={t(
            '使用 Kimi 官方设备码授权登录，生成独立设备会话，令牌到期前会自动刷新。',
          )}
        />

        <div>
          <Text type='tertiary' size='small'>
            {t('账户区域')}
          </Text>
          <RadioGroup
            value={region}
            disabled={phase !== 'idle' && phase !== 'failed'}
            onChange={(e) => setRegion(e.target.value)}
            type='button'
          >
            <Radio value='cn'>{t('Kimi 国内站 (kimi.com)')}</Radio>
            <Radio value='global'>{t('Kimi 海外站 (kimi.ai)')}</Radio>
          </RadioGroup>
        </div>

        {phase === 'starting' && (
          <Space>
            <Spin size='small' />
            <Text type='tertiary'>{t('正在初始化授权…')}</Text>
          </Space>
        )}

        {phase === 'authorizing' && (
          <Space vertical spacing='tight' style={{ width: '100%' }}>
            <Space>
              <Spin size='small' />
              <Text type='tertiary'>{t('等待授权完成…')}</Text>
            </Space>
            <Space>
              <Text>{t('验证码：')}</Text>
              <Tag color='blue' size='large'>
                {userCode}
              </Tag>
            </Space>
            {(verificationUrlComplete || verificationUrl) && (
              <Button
                theme='outline'
                onClick={() =>
                  window.open(
                    verificationUrlComplete || verificationUrl,
                    '_blank',
                    'noopener',
                  )
                }
              >
                {t('打开授权页面')}
              </Button>
            )}
            <Text type='tertiary' size='small'>
              {t('请在页面确认验证码并完成登录，授权成功后此处会自动更新。')}
            </Text>
          </Space>
        )}

        {phase === 'ready' && (
          <Space vertical spacing='tight' style={{ width: '100%' }}>
            <Text type='success'>
              {isChannelMode
                ? t('授权成功，渠道密钥已更新')
                : t('凭证已生成，保存渠道后生效')}
            </Text>
            {Number(result?.expires_at) > 0 && (
              <Text type='tertiary' size='small'>
                {t('过期时间')}：
                {new Date(Number(result.expires_at) * 1000).toLocaleString()}
              </Text>
            )}
          </Space>
        )}

        {phase === 'failed' && failure && <Text type='danger'>{failure}</Text>}

        <Text type='tertiary' size='small'>
          {t(
            '提示：设备授权会创建独立设备会话；直接粘贴本机 CLI 凭证 JSON 会与本地 CLI 共享 refresh_token，轮换时可能互相失效。',
          )}
        </Text>
      </Space>
    </Modal>
  );
};

export default KimiCodeOAuthModal;
