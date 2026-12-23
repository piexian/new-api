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
import {
  CircleCheck,
  CircleX,
  Copy,
  ExternalLink,
  KeyRound,
  Loader2,
} from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from '@/components/ui/field'
import { IconBadge } from '@/components/ui/icon-badge'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { formatTimestampToDate } from '@/lib/format'

import {
  pollKimiCodeAuth,
  startKimiCodeAuth,
  type KimiCodeRegion,
} from '../../api'

type KimiCodeAuthDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  /**
   * 传入有效 channelId（>0）时为渠道重授权模式（后端直接写入渠道 key）；
   * 不传时为新建/表单填充模式（就绪后通过 onKeyGenerated 返回凭证 JSON）。
   */
  channelId?: number
  initialRegion?: KimiCodeRegion
  onKeyGenerated?: (
    key: string,
    info: {
      region: KimiCodeRegion
      base_url?: string
      expires_at?: number
    }
  ) => void
  onAuthorized?: () => void
}

type FlowPhase = 'idle' | 'starting' | 'authorizing' | 'failed' | 'ready'

const DEFAULT_POLL_INTERVAL_MS = 5000
const DEFAULT_EXPIRES_IN_SECONDS = 1800

export function KimiCodeAuthDialog({
  open,
  onOpenChange,
  channelId,
  initialRegion,
  onKeyGenerated,
  onAuthorized,
}: KimiCodeAuthDialogProps) {
  const { t } = useTranslation()
  const { copyToClipboard } = useCopyToClipboard()

  const resolvedChannelId =
    channelId != null && Number.isFinite(channelId) && channelId > 0
      ? channelId
      : undefined
  const isChannelMode = resolvedChannelId !== undefined

  const [region, setRegion] = useState<KimiCodeRegion>(initialRegion ?? 'cn')
  const [phase, setPhase] = useState<FlowPhase>('idle')
  const [userCode, setUserCode] = useState('')
  const [verificationUrl, setVerificationUrl] = useState('')
  const [verificationUrlComplete, setVerificationUrlComplete] = useState('')
  const [failure, setFailure] = useState('')
  const [pollRetrying, setPollRetrying] = useState(false)
  const [result, setResult] = useState<{
    region?: KimiCodeRegion
    base_url?: string
    expires_at?: number
  } | null>(null)

  const pollTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const closedRef = useRef(true)
  const generationRef = useRef(0)
  const busyRef = useRef(false)
  const intervalMsRef = useRef(DEFAULT_POLL_INTERVAL_MS)
  const deadlineRef = useRef(0)
  const activeRegionRef = useRef<KimiCodeRegion>(initialRegion ?? 'cn')
  const onKeyGeneratedRef = useRef(onKeyGenerated)
  const onAuthorizedRef = useRef(onAuthorized)
  const tRef = useRef(t)

  useEffect(() => {
    onKeyGeneratedRef.current = onKeyGenerated
    onAuthorizedRef.current = onAuthorized
    tRef.current = t
  }, [onKeyGenerated, onAuthorized, t])

  const clearPollTimer = useCallback(() => {
    if (pollTimerRef.current) {
      clearTimeout(pollTimerRef.current)
      pollTimerRef.current = null
    }
  }, [])

  const resetState = useCallback(() => {
    generationRef.current += 1
    clearPollTimer()
    busyRef.current = false
    deadlineRef.current = 0
    intervalMsRef.current = DEFAULT_POLL_INTERVAL_MS
    setPhase('idle')
    setUserCode('')
    setVerificationUrl('')
    setVerificationUrlComplete('')
    setFailure('')
    setPollRetrying(false)
    setResult(null)
  }, [clearPollTimer])

  const expireFlow = useCallback(() => {
    busyRef.current = false
    clearPollTimer()
    setPollRetrying(false)
    setPhase('failed')
    setFailure(tRef.current('Authorization flow expired, please retry'))
  }, [clearPollTimer])

  const schedulePoll = useCallback(
    (channelIdForPoll: number | undefined, generation: number) => {
      clearPollTimer()
      pollTimerRef.current = setTimeout(async () => {
        if (closedRef.current || generation !== generationRef.current) return
        if (deadlineRef.current > 0 && Date.now() >= deadlineRef.current) {
          expireFlow()
          return
        }
        try {
          const response = await pollKimiCodeAuth(channelIdForPoll)
          if (closedRef.current || generation !== generationRef.current) return
          if (deadlineRef.current > 0 && Date.now() >= deadlineRef.current) {
            expireFlow()
            return
          }
          if (!response.success) {
            // 会话暂时异常或网络抖动：保持轮询，到达 deadline 后统一过期。
            setPollRetrying(true)
            schedulePoll(channelIdForPoll, generation)
            return
          }
          const status = response.data?.status
          const interval = Number(response.data?.interval_ms)
          if (Number.isFinite(interval) && interval > 0) {
            intervalMsRef.current = Math.max(interval, 1000)
          }
          if (status === 'ready') {
            busyRef.current = false
            setPollRetrying(false)
            setPhase('ready')
            setResult({
              region: response.data?.region,
              base_url: response.data?.base_url,
              expires_at: response.data?.expires_at,
            })
            if (channelIdForPoll != null && channelIdForPoll > 0) {
              toast.success(tRef.current('Credential updated'))
              onAuthorizedRef.current?.()
            } else {
              const key = response.data?.key
              if (key) {
                onKeyGeneratedRef.current?.(key, {
                  region: response.data?.region ?? activeRegionRef.current,
                  base_url: response.data?.base_url,
                  expires_at: response.data?.expires_at,
                })
              }
              toast.success(tRef.current('Credential generated'))
            }
            return
          }
          if (status === 'denied') {
            busyRef.current = false
            clearPollTimer()
            setPollRetrying(false)
            setPhase('failed')
            setFailure(tRef.current('Authorization denied'))
            return
          }
          if (status === 'expired') {
            expireFlow()
            return
          }
          setPollRetrying(false)
          schedulePoll(channelIdForPoll, generation)
        } catch {
          if (!closedRef.current && generation === generationRef.current) {
            if (deadlineRef.current > 0 && Date.now() >= deadlineRef.current) {
              expireFlow()
              return
            }
            setPollRetrying(true)
            schedulePoll(channelIdForPoll, generation)
          }
        }
      }, intervalMsRef.current)
    },
    [clearPollTimer, expireFlow]
  )

  const startFlow = useCallback(async () => {
    if (closedRef.current || busyRef.current) return
    busyRef.current = true
    const generation = ++generationRef.current
    clearPollTimer()
    setFailure('')
    setResult(null)
    setPollRetrying(false)
    setUserCode('')
    setVerificationUrl('')
    setVerificationUrlComplete('')
    setPhase('starting')
    activeRegionRef.current = region
    try {
      const response = await startKimiCodeAuth(region, resolvedChannelId)
      if (closedRef.current || generation !== generationRef.current) return
      if (!response.success || !response.data?.user_code) {
        busyRef.current = false
        setPhase('failed')
        setFailure(
          response.message || tRef.current('Failed to start authorization')
        )
        return
      }
      setUserCode(response.data.user_code)
      setVerificationUrl(response.data.verification_url || '')
      setVerificationUrlComplete(response.data.verification_url_complete || '')
      const interval = Number(response.data.interval_ms)
      intervalMsRef.current =
        Number.isFinite(interval) && interval > 0
          ? Math.max(interval, 1000)
          : DEFAULT_POLL_INTERVAL_MS
      const expiresIn = Number(response.data.expires_in)
      const effectiveExpiresIn =
        Number.isFinite(expiresIn) && expiresIn > 0
          ? Math.max(expiresIn, 60)
          : DEFAULT_EXPIRES_IN_SECONDS
      deadlineRef.current = Date.now() + effectiveExpiresIn * 1000
      setPhase('authorizing')
      schedulePoll(resolvedChannelId, generation)
    } catch (error: unknown) {
      if (closedRef.current || generation !== generationRef.current) return
      busyRef.current = false
      setPhase('failed')
      setFailure(
        error instanceof Error
          ? error.message
          : tRef.current('Failed to start authorization')
      )
    }
  }, [clearPollTimer, region, resolvedChannelId, schedulePoll])

  useEffect(() => {
    closedRef.current = !open
    resetState()
    if (open) {
      const nextRegion = initialRegion ?? 'cn'
      setRegion(nextRegion)
      activeRegionRef.current = nextRegion
    }
    return () => {
      closedRef.current = true
      generationRef.current += 1
      clearPollTimer()
    }
  }, [open, initialRegion, resolvedChannelId, resetState, clearPollTimer])

  const handleClose = () => {
    closedRef.current = true
    resetState()
    onOpenChange(false)
  }

  const regionDisabled = phase !== 'idle' && phase !== 'failed'
  const authorizeUrl = verificationUrlComplete || verificationUrl

  return (
    <Dialog
      open={open}
      onOpenChange={(v) => {
        if (!v) handleClose()
      }}
      title={t('Kimi Code OAuth Login')}
      description={
        isChannelMode
          ? t('Re-authorize Kimi Code for an existing channel')
          : t('Sign in with a Kimi account to generate the channel credential')
      }
      contentHeight='auto'
      contentClassName='sm:max-w-md'
      bodyClassName='space-y-4'
      footer={
        <Button type='button' variant='outline' onClick={handleClose}>
          {t('Close')}
        </Button>
      }
    >
      <div className='space-y-4 py-2'>
        <div className='bg-muted/50 rounded-lg border p-4'>
          <div className='text-muted-foreground mb-2 flex items-center gap-2 text-sm'>
            <IconBadge tone='info' size='xs'>
              <KeyRound />
            </IconBadge>
            <span>{t('Kimi Code uses an official OAuth credential')}</span>
          </div>
          <div className='text-muted-foreground text-xs'>
            {t(
              "Sign in with Kimi's official device authorization flow. An independent device session is created and tokens refresh automatically."
            )}
          </div>
        </div>

        <p className='text-muted-foreground text-xs'>
          {t(
            'Tip: Device login creates a separate device session. Pasting a local CLI credential file shares its rotating refresh token with the local CLI.'
          )}
        </p>

        <FieldSet disabled={regionDisabled}>
          <FieldLegend variant='label'>{t('Account region')}</FieldLegend>
          <RadioGroup
            value={region}
            disabled={regionDisabled}
            onValueChange={(value) => {
              if (!regionDisabled && (value === 'cn' || value === 'global')) {
                setRegion(value)
              }
            }}
          >
            <FieldGroup className='gap-3'>
              <Field orientation='horizontal' data-disabled={regionDisabled}>
                <RadioGroupItem value='cn' id='kimicode-region-cn' />
                <FieldLabel htmlFor='kimicode-region-cn'>
                  {t('Kimi China (kimi.com)')}
                </FieldLabel>
              </Field>
              <Field orientation='horizontal' data-disabled={regionDisabled}>
                <RadioGroupItem value='global' id='kimicode-region-global' />
                <FieldLabel htmlFor='kimicode-region-global'>
                  {t('Kimi Global (kimi.ai)')}
                </FieldLabel>
              </Field>
            </FieldGroup>
          </RadioGroup>
        </FieldSet>

        {phase === 'starting' && (
          <div className='text-muted-foreground flex items-center gap-2 text-sm'>
            <Loader2 className='h-4 w-4 animate-spin' />
            {t('Initializing authorization flow…')}
          </div>
        )}

        {phase === 'authorizing' && (
          <div className='space-y-3'>
            <div className='text-muted-foreground flex items-center gap-2 text-sm'>
              <Loader2 className='h-4 w-4 animate-spin' />
              {t('Waiting for authorization to complete…')}
            </div>
            <div className='flex flex-wrap items-center gap-2'>
              <span className='text-muted-foreground text-sm'>
                {t('Verification code:')}
              </span>
              <code className='bg-muted rounded px-3 py-1.5 font-mono text-base font-semibold tracking-widest'>
                {userCode}
              </code>
              <Button
                type='button'
                variant='outline'
                size='sm'
                disabled={!userCode}
                onClick={() => {
                  void copyToClipboard(userCode)
                }}
              >
                <Copy className='mr-1.5 h-3.5 w-3.5' />
                {t('Copy')}
              </Button>
            </div>
            {authorizeUrl && (
              <Button
                type='button'
                className='w-full'
                onClick={() => {
                  window.open(authorizeUrl, '_blank', 'noopener,noreferrer')
                }}
              >
                <ExternalLink className='mr-2 h-4 w-4' />
                {t('Open Authorization Page')}
              </Button>
            )}
            {pollRetrying && (
              <div className='text-muted-foreground text-xs'>
                {t('Network fluctuation, retrying…')}
              </div>
            )}
          </div>
        )}

        {phase === 'ready' && (
          <div className='space-y-2'>
            <div className='flex items-center gap-2 text-sm'>
              <IconBadge tone='success' size='xs'>
                <CircleCheck />
              </IconBadge>
              <span>
                {isChannelMode
                  ? t('Credential updated')
                  : t('Credential generated and filled into the form')}
              </span>
            </div>
            {result?.base_url && (
              <div className='text-muted-foreground text-xs break-all'>
                {t('Base URL')}: {result.base_url}
              </div>
            )}
            {result?.expires_at && (
              <div className='text-muted-foreground text-xs'>
                {t('Token expires at')}{' '}
                {formatTimestampToDate(result.expires_at, 'seconds')}
              </div>
            )}
          </div>
        )}

        {phase === 'failed' && failure && (
          <div className='flex items-center gap-2 text-sm'>
            <IconBadge tone='destructive' size='xs'>
              <CircleX />
            </IconBadge>
            <span>{failure}</span>
          </div>
        )}

        {(phase === 'idle' || phase === 'failed') && (
          <Button
            type='button'
            className='w-full'
            onClick={() => {
              void startFlow()
            }}
          >
            {phase === 'failed' ? t('Retry') : t('Start Authorization')}
          </Button>
        )}
      </div>
    </Dialog>
  )
}
