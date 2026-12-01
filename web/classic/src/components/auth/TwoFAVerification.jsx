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
import {
  API,
  clearAuthFailure,
  extractAuthErrorMessage,
  extractBlockingAuthFailure,
  openAuthFailurePage,
  showSuccess,
} from '../../helpers';
import {
  Banner,
  Button,
  Card,
  Divider,
  Form,
  Input,
  Typography,
} from '@douyinfe/semi-ui';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';

const { Title, Text, Paragraph } = Typography;

const TwoFAVerification = ({ onSuccess, onBack, isModal = false }) => {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);
  const [useBackupCode, setUseBackupCode] = useState(false);
  const [verificationCode, setVerificationCode] = useState('');
  const [formError, setFormError] = useState('');

  const handleCodeChange = (value) => {
    setVerificationCode(value);
    if (formError) {
      setFormError('');
    }
  };

  const handleSubmit = async () => {
    setFormError('');
    if (!verificationCode) {
      setFormError(t('请输入验证码'));
      return;
    }
    // Validate code format
    if (useBackupCode && verificationCode.length !== 8) {
      setFormError(t('备用码必须是8位'));
      return;
    } else if (!useBackupCode && !/^\d{6}$/.test(verificationCode)) {
      setFormError(t('验证码必须是6位数字'));
      return;
    }

    setLoading(true);
    try {
      const res = await API.post(
        '/api/user/login/2fa',
        {
          code: verificationCode,
        },
        { skipErrorHandler: true },
      );

      if (res.data.success) {
        clearAuthFailure();
        showSuccess(t('登录成功'));
        // 保存用户信息到本地存储
        localStorage.setItem('user', JSON.stringify(res.data.data));
        if (onSuccess) {
          onSuccess(res.data.data);
        }
      } else {
        const blocking = extractBlockingAuthFailure(res.data, {
          method: '2fa',
        });
        if (blocking) {
          openAuthFailurePage(blocking);
          return;
        }
        setFormError(extractAuthErrorMessage(res.data, t('验证失败，请重试')));
      }
    } catch (error) {
      const blocking = extractBlockingAuthFailure(error, { method: '2fa' });
      if (blocking) {
        openAuthFailurePage(blocking);
        return;
      }
      setFormError(extractAuthErrorMessage(error, t('验证失败，请重试')));
    } finally {
      setLoading(false);
    }
  };

  const handleKeyPress = (e) => {
    if (e.key === 'Enter') {
      handleSubmit();
    }
  };

  if (isModal) {
    return (
      <div className='space-y-4'>
        <Paragraph className='text-gray-600 dark:text-gray-300'>
          请输入认证器应用显示的验证码完成登录
        </Paragraph>

        {formError ? (
          <Banner
            type='danger'
            fullMode={false}
            bordered
            closeIcon={null}
            description={formError}
            className='!rounded-lg'
          />
        ) : null}

        <Form onSubmit={handleSubmit}>
          <Form.Slot label={useBackupCode ? '备用码' : '验证码'}>
            <Input
              placeholder={
                useBackupCode ? '请输入8位备用码' : '请输入6位验证码'
              }
              inputMode={useBackupCode ? 'text' : 'numeric'}
              value={verificationCode}
              onChange={handleCodeChange}
              onKeyPress={handleKeyPress}
              size='large'
              style={{ marginBottom: 16 }}
              autoFocus
            />
          </Form.Slot>

          <Button
            htmlType='submit'
            type='primary'
            loading={loading}
            block
            size='large'
            style={{ marginBottom: 16 }}
          >
            验证并登录
          </Button>
        </Form>

        <Divider />

        <div style={{ textAlign: 'center' }}>
          <Button
            theme='borderless'
            type='tertiary'
            onClick={() => {
              setUseBackupCode(!useBackupCode);
              setVerificationCode('');
              setFormError('');
            }}
            style={{ marginRight: 16, color: '#1890ff', padding: 0 }}
          >
            {useBackupCode ? '使用认证器验证码' : '使用备用码'}
          </Button>

          {onBack && (
            <Button
              theme='borderless'
              type='tertiary'
              onClick={onBack}
              style={{ color: '#1890ff', padding: 0 }}
            >
              返回登录
            </Button>
          )}
        </div>

        <div className='bg-gray-50 dark:bg-gray-800 rounded-lg p-3'>
          <Text size='small' type='secondary'>
            <strong>提示：</strong>
            <br />
            • 验证码每30秒更新一次
            <br />
            • 如果无法获取验证码，请使用备用码
            <br />• 每个备用码只能使用一次
          </Text>
        </div>
      </div>
    );
  }

  return (
    <div
      style={{
        display: 'flex',
        justifyContent: 'center',
        alignItems: 'center',
        minHeight: '60vh',
      }}
    >
      <Card style={{ width: 400, padding: 24 }}>
        <div style={{ textAlign: 'center', marginBottom: 24 }}>
          <Title heading={3}>两步验证</Title>
          <Paragraph type='secondary'>
            请输入认证器应用显示的验证码完成登录
          </Paragraph>
        </div>

        {formError ? (
          <Banner
            type='danger'
            fullMode={false}
            bordered
            closeIcon={null}
            description={formError}
            className='mb-4 !rounded-lg'
          />
        ) : null}

        <Form onSubmit={handleSubmit}>
          <Form.Slot label={useBackupCode ? '备用码' : '验证码'}>
            <Input
              placeholder={
                useBackupCode ? '请输入8位备用码' : '请输入6位验证码'
              }
              inputMode={useBackupCode ? 'text' : 'numeric'}
              value={verificationCode}
              onChange={handleCodeChange}
              onKeyPress={handleKeyPress}
              size='large'
              style={{ marginBottom: 16 }}
              autoFocus
            />
          </Form.Slot>

          <Button
            htmlType='submit'
            type='primary'
            loading={loading}
            block
            size='large'
            style={{ marginBottom: 16 }}
          >
            验证并登录
          </Button>
        </Form>

        <Divider />

        <div style={{ textAlign: 'center' }}>
          <Button
            theme='borderless'
            type='tertiary'
            onClick={() => {
              setUseBackupCode(!useBackupCode);
              setVerificationCode('');
              setFormError('');
            }}
            style={{ marginRight: 16, color: '#1890ff', padding: 0 }}
          >
            {useBackupCode ? '使用认证器验证码' : '使用备用码'}
          </Button>

          {onBack && (
            <Button
              theme='borderless'
              type='tertiary'
              onClick={onBack}
              style={{ color: '#1890ff', padding: 0 }}
            >
              返回登录
            </Button>
          )}
        </div>

        <div
          style={{
            marginTop: 24,
            padding: 16,
            background: '#f6f8fa',
            borderRadius: 6,
          }}
        >
          <Text size='small' type='secondary'>
            <strong>提示：</strong>
            <br />
            • 验证码每30秒更新一次
            <br />
            • 如果无法获取验证码，请使用备用码
            <br />• 每个备用码只能使用一次
          </Text>
        </div>
      </Card>
    </div>
  );
};

export default TwoFAVerification;
