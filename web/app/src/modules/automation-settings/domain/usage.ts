import type { components } from '@/shared/api/schema'

export type DailyUsage = components['schemas']['DailyAutomationUsage']
export type UsageMetric = components['schemas']['DailyUsageMetric']

export function metricText(metric?: UsageMetric) {
  if (!metric) return '读取中'
  return metric.unlimited ? '不限' : `${metric.used}/${metric.limit ?? 0}`
}

export function remainingText(metric?: UsageMetric) {
  if (!metric) return '正在读取今日用量'
  if (metric.unlimited) return '次数不限'
  return `剩余 ${metric.remaining ?? 0} 次`
}
