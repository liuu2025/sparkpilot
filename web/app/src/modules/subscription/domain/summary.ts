import type { components } from '@/shared/api/schema'
import { dateTime } from '@/shared/lib/format'

export type SubscriptionSummary = components['schemas']['SubscriptionSummary']

export function subscriptionSummaryText(summary: SubscriptionSummary) {
  switch (summary.state) {
    case 'unlimited':
      return '管理员 · 权益不限'
    case 'active':
      return `有效至 ${dateTime(summary.active_until, true)}`
    case 'scheduled':
      return `将于 ${dateTime(summary.next_starts_at, true)} 生效`
    case 'expired':
      return `已于 ${dateTime(summary.last_expired_at, true)} 到期`
    default:
      return '从未开通套餐'
  }
}

export function subscriptionSummaryTone(summary: SubscriptionSummary) {
  return summary.state === 'unlimited' || summary.state === 'active'
    ? 'good'
    : summary.state === 'scheduled'
      ? 'neutral'
      : 'warning'
}
