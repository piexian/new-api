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
import { CHANNEL_TYPE_KIMI_CODE } from '../constants'
import type { Channel } from '../types'

const CHANNEL_TYPE_MINIMAX = 35
const CHANNEL_TYPE_ZHIPU = 16
const CHANNEL_TYPE_ZHIPU_V4 = 26
const CHANNEL_TYPE_MOONSHOT = 25
const CHANNEL_TYPE_QWEN_TOKEN_PLAN = 69

const ZHIPU_CODING_PLAN_SPECIAL_BASE_URLS = new Set([
  'glm-coding-plan',
  'glm-coding-plan-international',
  'zcode-start-plan',
])

const ZHIPU_CODING_PLAN_DOMAINS = [
  'api.z.ai',
  'open.bigmodel.cn',
  'dev.bigmodel.cn',
  'www.bigmodel.cn',
  'zcode.z.ai',
]

const KIMI_CODING_PLAN_BASE_URL = 'kimi-coding-plan'

export function isKimiCodeChannel(channel: Channel): boolean {
  return channel.type === CHANNEL_TYPE_KIMI_CODE
}

export function isKimiCodingPlanChannel(channel: Channel): boolean {
  if (isKimiCodeChannel(channel)) {
    return true
  }
  if (channel.type !== CHANNEL_TYPE_MOONSHOT) {
    return false
  }
  const baseURL = String(channel.base_url || '').trim()
  if (baseURL === KIMI_CODING_PLAN_BASE_URL) {
    return true
  }
  const normalized = baseURL.toLowerCase().replace(/\/+$/, '')
  return normalized.endsWith('/coding') || normalized.endsWith('/coding/v1')
}

export function isMiniMaxTokenPlanChannel(channel: Channel): boolean {
  return channel.type === CHANNEL_TYPE_MINIMAX
}

export function isMiniMaxCodeChannel(channel: Channel): boolean {
  return channel.type === 81
}

export function isQwenTokenPlanChannel(channel: Channel): boolean {
  return channel.type === CHANNEL_TYPE_QWEN_TOKEN_PLAN
}

export function isZhipuCodingPlanChannel(channel: Channel): boolean {
  if (![CHANNEL_TYPE_ZHIPU, CHANNEL_TYPE_ZHIPU_V4].includes(channel.type)) {
    return false
  }

  const baseURL = String(channel.base_url || '').trim()
  if (ZHIPU_CODING_PLAN_SPECIAL_BASE_URLS.has(baseURL)) {
    return true
  }

  const normalized = baseURL.toLowerCase().replace(/\/+$/, '')
  return ZHIPU_CODING_PLAN_DOMAINS.some((domain) => normalized.includes(domain))
}

const ZCODE_START_PLAN_BASE_URL = 'zcode-start-plan'

// StartPlan 免费档代理渠道（zcode.z.ai，密钥为 zcodeJwtToken），
// 支持面板内一键重授权（设备码式 OAuth）。
export function isZcodeStartPlanChannel(channel: Channel): boolean {
  if (![CHANNEL_TYPE_ZHIPU, CHANNEL_TYPE_ZHIPU_V4].includes(channel.type)) {
    return false
  }

  const baseURL = String(channel.base_url || '').trim()
  if (baseURL === ZCODE_START_PLAN_BASE_URL) {
    return true
  }

  const normalized = baseURL.toLowerCase().replace(/\/+$/, '')
  return normalized.includes('zcode.z.ai') && normalized.includes('zcode-plan')
}
