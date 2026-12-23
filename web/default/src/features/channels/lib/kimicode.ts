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

export type KimiCodeRegion = 'cn' | 'global'

export const KIMI_CODE_DEFAULT_BASE_URL = 'https://api.kimi.com/coding'
export const KIMI_CODE_GLOBAL_BASE_URL = 'https://api.kimi.ai/coding'

export const KIMI_CODE_DEFAULT_MODELS = [
  'k3.2-flash',
  'k3.1-pro',
  'k3.1-pro-highspeed',
  'k3',
  'k3-256k',
  'kimi-for-coding',
  'kimi-for-coding-highspeed',
] as const

export function isKimiCodeChannelType(type: number): boolean {
  return type === CHANNEL_TYPE_KIMI_CODE
}

export function kimiCodeRegionFromBaseUrl(
  baseUrl?: string | null
): KimiCodeRegion {
  const trimmed = String(baseUrl || '')
    .trim()
    .toLowerCase()
  if (!trimmed) return 'cn'
  try {
    const url = new URL(
      trimmed.includes('://') ? trimmed : `https://${trimmed}`
    )
    return url.hostname.includes('kimi.ai') ? 'global' : 'cn'
  } catch {
    return trimmed.includes('kimi.ai') ? 'global' : 'cn'
  }
}
