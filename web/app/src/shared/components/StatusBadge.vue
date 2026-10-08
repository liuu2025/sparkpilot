<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{ status: string; label?: string }>()
const names: Record<string, string> = {
  active: '正常',
  disabled: '已禁用',
  cancelled: '已取消',
  completed: '已完成',
  completed_recovered: '已完成（发生过恢复）',
  completed_with_errors: '部分异常',
  aborted: '已中止',
  created: '等待开始',
  initializing: '页面准备中',
  running_fast_scan: '快速扫描中',
  running_precise_fallback: '精确兜底中',
  recovering: '恢复中',
  queued: '排队中',
  running: '执行中',
  valid: '登录有效',
  invalid: '登录已失效',
  mismatch: '登录账号不匹配',
  unknown: '暂时无法确认',
  unchecked: '尚未检测',
  checking: '检测中',
  pending: '待处理',
  locating: '定位中',
  opened: '会话已打开',
  retry_pending: '等待兜底',
  sending: '发送中',
  sent: '发送成功',
  dry_run_verified: '检查通过',
  send_failed: '发送失败',
  send_unknown: '结果未知',
  target_unpinned: '已取消置顶',
  conversation_missing: '未找到对象',
  locate_failed: '定位失败',
  locate_timeout: '定位超时',
  conversation_mismatch: '会话不匹配',
  skipped_daily_limit: '额度未选',
  task_timeout: '任务超时',
  account_management_ended: '管理已结束',
  unused: '未使用',
  redeemed: '已兑换',
  revoked: '已作废',
  scheduled: '未开始',
  claiming: '领取中',
  ended: '已结束',
  withdrawn: '已撤回',
  expired: '已过期',
  terminated: '已终止',
}
const tone = computed(() =>
  ['active', 'completed', 'valid', 'sent', 'dry_run_verified', 'redeemed', 'claiming'].includes(props.status)
    ? 'good'
    : [
          'aborted',
          'invalid',
          'mismatch',
          'send_failed',
          'locate_failed',
          'locate_timeout',
          'conversation_mismatch',
          'task_timeout',
          'conversation_missing',
          'revoked',
          'withdrawn',
          'terminated',
        ].includes(props.status)
      ? 'bad'
      : ['completed_recovered', 'completed_with_errors', 'unknown', 'send_unknown'].includes(
            props.status,
          )
        ? 'warn'
        : 'neutral',
)
const live = computed(() =>
  [
    'initializing',
    'running_fast_scan',
    'running_precise_fallback',
    'recovering',
    'running',
    'checking',
    'locating',
    'sending',
    'claiming',
  ].includes(props.status),
)
</script>
<template>
  <span class="badge" :class="[tone, { 'is-live': live }]"
    ><span class="badge-dot" />{{ label || names[status] || '未知状态' }}</span
  >
</template>
