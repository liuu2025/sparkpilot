import type { components } from '@/shared/api/schema'
export type Target = components['schemas']['AutomationTarget']
export type RunMethodCounts = {
  fast_scan: number
  precise_fallback: number
  direct_open?: number
  scroll_click_fallback?: number
  not_started: number
}
export type Run = components['schemas']['AutomationRun'] & {
  account_douyin_id?: string
  owner_state?: string
  method_counts: RunMethodCounts
}
export interface Summary {
  total: number
  completed: number
  recovered: number
  with_errors: number
  active: number
  selected: number
  success: number
  failed: number
  unknown: number
  dry_verified: number
  dry_failed: number
  fast_scan: number
  precise_fallback: number
  direct_open?: number
  scroll_click_fallback?: number
}
export interface RunPage {
  runs: Run[]
  total: number
}
export interface TargetPage {
  targets: Target[]
  total: number
  limit: number
  offset: number
}
export const emptySummary: Summary = {
  total: 0,
  completed: 0,
  recovered: 0,
  with_errors: 0,
  active: 0,
  selected: 0,
  success: 0,
  failed: 0,
  unknown: 0,
  dry_verified: 0,
  dry_failed: 0,
  fast_scan: 0,
  precise_fallback: 0,
  direct_open: 0,
  scroll_click_fallback: 0,
}
export const sourceName = (source: string) =>
  ({ test: '测试发送', scheduled: '定时发送', dry_run: '管理员只读检查' })[source] || source
export const hasModernMethods = (counts?: {
  direct_open?: number
  scroll_click_fallback?: number
}) => Boolean((counts?.direct_open || 0) > 0 || (counts?.scroll_click_fallback || 0) > 0)
export const methodSummaryText = (counts: RunMethodCounts) => {
  const direct = counts.direct_open || 0
  const scroll = counts.scroll_click_fallback || 0
  if (direct > 0 || scroll > 0) {
    if (counts.fast_scan > 0 || counts.precise_fallback > 0) {
      return `直开 ${direct} · 滚动 ${scroll} · 旧 ${counts.fast_scan + counts.precise_fallback}`
    }
    return `直开 ${direct} · 滚动兜底 ${scroll}`
  }
  return `快速 ${counts.fast_scan} · 兜底 ${counts.precise_fallback}`
}
export const displayRunStatus = (run: Run) =>
  run.status === 'completed_with_errors' &&
  run.failed_count === 0 &&
  run.unknown_count === 0 &&
  run.pending_count === 0 &&
  ((run.global_recovery_attempts || 0) > 0 || (run.worker_restart_attempts || 0) > 0)
    ? 'completed_recovered'
    : run.status
export const finished = (status: string) =>
  ['completed', 'completed_with_errors', 'aborted'].includes(status)
