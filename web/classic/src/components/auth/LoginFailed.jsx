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

import React, { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Button, Card, Tag, Typography } from '@douyinfe/semi-ui';
import {
  Home,
  LogIn,
  RotateCcw,
  ShieldAlert,
  ShieldBan,
  UserRound,
} from 'lucide-react';
import ReactMarkdown from 'react-markdown';
import RemarkGfm from 'remark-gfm';
import RemarkBreaks from 'remark-breaks';
import RehypeRaw from 'rehype-raw';
import RehypeSanitize from 'rehype-sanitize';
import { useTranslation } from 'react-i18next';
import {
  AUTH_FAILURE_EVENT,
  clearAuthFailure,
  getLogo,
  getSystemName,
  readAuthFailure,
} from '../../helpers';

const { Title, Text } = Typography;

function hasContent(value) {
  return typeof value === 'string' && value.trim().length > 0;
}

function getMethodLabel(method, t) {
  if (!method) return '';
  const map = {
    password: t('密码'),
    passkey: 'Passkey',
    '2fa': t('两步验证'),
    github: 'GitHub',
    discord: 'Discord',
    oidc: 'OIDC',
    linuxdo: 'LinuxDO',
    nodeloc: 'NodeLoc',
    qq: 'QQ',
    steam: 'Steam',
    telegram: 'Telegram',
    wechat: t('微信'),
  };
  return map[String(method).toLowerCase()] || method;
}

function getFailureCategoryLabel(code, t) {
  switch (code) {
    case 'oauth_github_account_too_young':
    case 'oauth_trust_level_low':
      return t('账号条件不满足');
    case 'oauth_register_disabled':
    case 'password_login_disabled':
    case 'oauth_not_enabled':
      return t('登录方式受限');
    case 'oauth_access_denied':
      return t('授权已取消');
    case 'oauth_state_invalid':
      return t('会话已过期');
    case 'oauth_email_repair_required':
    case 'oauth_email_already_bound':
    case 'oauth_ownership_transfer_unavailable':
    case 'oauth_already_bound':
      return t('账号冲突');
    case 'oauth_user_deleted':
      return t('账号不可用');
    case 'browser_env_invalid':
      return t('环境受限');
    case 'ip_banned':
      return t('IP 受限');
    default:
      return t('认证错误');
  }
}

const LoginFailed = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const logo = getLogo();
  const systemName = getSystemName();
  const [payload, setPayload] = useState(() => readAuthFailure());

  useEffect(() => {
    const handleEvent = (event) => {
      if (event?.detail) {
        setPayload(event.detail);
      }
    };
    window.addEventListener(AUTH_FAILURE_EVENT, handleEvent);
    return () => {
      window.removeEventListener(AUTH_FAILURE_EVENT, handleEvent);
    };
  }, []);

  const isDisabled = payload?.variant === 'disabled';
  const isBindMode = payload?.mode === 'bind';

  const accountMeta = useMemo(() => {
    const items = [];
    if (
      payload?.userId !== undefined &&
      payload.userId !== null &&
      String(payload.userId).trim() !== '' &&
      String(payload.userId) !== '0'
    ) {
      items.push(`ID: ${payload.userId}`);
    }
    if (hasContent(payload?.username)) {
      items.push(payload.username.trim());
    }
    return items.join(' · ');
  }, [payload?.userId, payload?.username]);

  const isTemporary = Number(payload?.disabledUntil) > 0;
  const unbanTime = useMemo(() => {
    if (!isTemporary) return '';
    return new Intl.DateTimeFormat(undefined, {
      dateStyle: 'medium',
      timeStyle: 'medium',
    }).format(new Date(payload.disabledUntil * 1000));
  }, [isTemporary, payload?.disabledUntil]);

  const methodLabel = useMemo(
    () => getMethodLabel(payload?.method, t),
    [payload?.method, t],
  );
  const categoryLabel = useMemo(
    () => getFailureCategoryLabel(payload?.code, t),
    [payload?.code, t],
  );

  const detailContent = useMemo(() => {
    if (!payload) {
      return t('未找到近期的登录失败详情，您可以返回首页或重新尝试登录。');
    }
    if (isDisabled) {
      if (hasContent(payload.reason)) return payload.reason.trim();
      if (hasContent(payload.message)) return payload.message.trim();
      return t('此账号已被封禁。');
    }
    if (hasContent(payload.reason)) return payload.reason.trim();
    if (hasContent(payload.message)) return payload.message.trim();
    return t('无法完成登录，请稍后重试。');
  }, [isDisabled, payload, t]);

  const title = useMemo(() => {
    if (hasContent(payload?.title)) return payload.title.trim();
    if (isDisabled) return t('账号已被封禁');
    if (isBindMode) return t('账号绑定失败');
    return t('登录失败');
  }, [isBindMode, isDisabled, payload?.title, t]);

  const subtitle = useMemo(() => {
    if (isDisabled) {
      return t('该账号的访问权限已被限制。');
    }
    if (isBindMode) {
      return methodLabel
        ? t('无法绑定您的 {{method}} 账号。', { method: methodLabel })
        : t('无法绑定该第三方账号。');
    }
    return methodLabel
      ? t('无法通过 {{method}} 完成登录。', {
          method: methodLabel,
        })
      : t('无法完成登录。');
  }, [isBindMode, isDisabled, methodLabel, t]);

  const handleGoHome = () => {
    clearAuthFailure();
    navigate('/', { replace: true });
  };

  const handleSecondaryAction = () => {
    clearAuthFailure();
    if (isBindMode) {
      if (typeof window !== 'undefined' && window.opener) {
        window.close();
        return;
      }
      navigate('/console/personal', { replace: true });
      return;
    }
    navigate('/login', { replace: true });
  };

  const secondaryLabel = useMemo(() => {
    if (isBindMode) {
      return typeof window !== 'undefined' && window.opener
        ? t('关闭窗口')
        : t('返回个人设置');
    }
    return isDisabled ? t('切换账号') : t('重新登录');
  }, [isBindMode, isDisabled, t]);

  return (
    <div className='classic-page-fill relative flex min-h-screen items-center justify-center bg-semi-color-bg-0 px-4 py-12'>
      <div className='w-full max-w-[620px]'>
        <div className='mb-6 flex items-center justify-center'>
          <Link
            to='/'
            onClick={clearAuthFailure}
            className='flex items-center gap-2 no-underline'
          >
            {logo ? (
              <img src={logo} alt='Logo' className='h-9 w-9 rounded-full' />
            ) : null}
            <Title heading={4} style={{ margin: 0 }}>
              {systemName}
            </Title>
          </Link>
        </div>

        <Card
          className='!rounded-2xl'
          bodyStyle={{ padding: '28px 24px' }}
          shadows='always'
        >
          <div className='flex flex-col gap-6'>
            <div className='flex flex-col items-center gap-3 text-center'>
              <div
                className='flex h-14 w-14 items-center justify-center rounded-2xl'
                style={{
                  background: isDisabled
                    ? 'var(--semi-color-danger-light-default)'
                    : 'var(--semi-color-warning-light-default)',
                  color: isDisabled
                    ? 'var(--semi-color-danger)'
                    : 'var(--semi-color-warning)',
                }}
              >
                {isDisabled ? (
                  <ShieldBan size={28} />
                ) : (
                  <ShieldAlert size={28} />
                )}
              </div>
              <div className='flex flex-col gap-1'>
                <Title heading={3} style={{ margin: 0 }}>
                  {title}
                </Title>
                <Text type='tertiary'>{subtitle}</Text>
              </div>
              {accountMeta ? (
                <Tag
                  size='large'
                  shape='circle'
                  prefixIcon={<UserRound size={13} />}
                >
                  {accountMeta}
                </Tag>
              ) : null}
            </div>

            {isDisabled ? (
              <div
                className={`grid gap-3 rounded-lg p-3.5 text-sm ${
                  isTemporary ? 'grid-cols-1 sm:grid-cols-2' : 'grid-cols-1'
                }`}
                style={{
                  border: '1px solid var(--semi-color-border)',
                  background: 'var(--semi-color-fill-0)',
                }}
              >
                <div>
                  <Text type='tertiary' size='small'>
                    {t('封禁类型')}
                  </Text>
                  <div className='mt-0.5 font-medium text-semi-color-text-0'>
                    {isTemporary ? t('临时封禁') : t('永久封禁')}
                  </div>
                </div>
                {isTemporary ? (
                  <div>
                    <Text type='tertiary' size='small'>
                      {t('自动解封时间')}
                    </Text>
                    <div className='mt-0.5 font-medium text-semi-color-text-0'>
                      {unbanTime}
                    </div>
                  </div>
                ) : null}
              </div>
            ) : payload ? (
              <div
                className={`grid gap-3 rounded-lg p-3.5 text-sm ${
                  methodLabel ? 'grid-cols-1 sm:grid-cols-2' : 'grid-cols-1'
                }`}
                style={{
                  border: '1px solid var(--semi-color-border)',
                  background: 'var(--semi-color-fill-0)',
                }}
              >
                {methodLabel ? (
                  <div>
                    <Text type='tertiary' size='small'>
                      {t('登录方式')}
                    </Text>
                    <div className='mt-0.5 font-medium text-semi-color-text-0'>
                      {methodLabel}
                    </div>
                  </div>
                ) : null}
                <div>
                  <Text type='tertiary' size='small'>
                    {t('失败类别')}
                  </Text>
                  <div className='mt-0.5 font-medium text-semi-color-text-0'>
                    {categoryLabel}
                  </div>
                </div>
              </div>
            ) : null}

            <div className='flex flex-col gap-2'>
              <Text type='tertiary' size='small' strong>
                {isDisabled ? t('封禁原因与详情') : t('失败原因')}
              </Text>
              <div
                className='max-h-[48vh] overflow-y-auto rounded-lg p-4 text-sm text-semi-color-text-0'
                style={{
                  border: '1px solid var(--semi-color-border)',
                  background: 'var(--semi-color-bg-1)',
                  lineHeight: 1.7,
                  wordBreak: 'break-word',
                }}
              >
                {isDisabled ? (
                  <ReactMarkdown
                    remarkPlugins={[RemarkGfm, RemarkBreaks]}
                    rehypePlugins={[RehypeRaw, RehypeSanitize]}
                    components={{
                      a: (props) => (
                        <a
                          {...props}
                          target='_blank'
                          rel='noopener noreferrer'
                        />
                      ),
                      p: (props) => (
                        <p {...props} style={{ margin: '0 0 12px' }} />
                      ),
                      ol: (props) => (
                        <ol
                          {...props}
                          style={{ paddingLeft: 22, margin: '0 0 12px' }}
                        />
                      ),
                      ul: (props) => (
                        <ul
                          {...props}
                          style={{ paddingLeft: 22, margin: '0 0 12px' }}
                        />
                      ),
                    }}
                  >
                    {detailContent}
                  </ReactMarkdown>
                ) : (
                  <div className='whitespace-pre-wrap'>{detailContent}</div>
                )}
              </div>
            </div>

            <div className='flex flex-col gap-3 pt-1 sm:flex-row'>
              <Button
                theme='solid'
                type='primary'
                size='large'
                block
                icon={<Home size={16} />}
                onClick={handleGoHome}
              >
                {t('返回首页')}
              </Button>
              <Button
                theme='outline'
                type='tertiary'
                size='large'
                block
                icon={
                  isDisabled ? <LogIn size={16} /> : <RotateCcw size={16} />
                }
                onClick={handleSecondaryAction}
              >
                {secondaryLabel}
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </div>
  );
};

export default LoginFailed;
