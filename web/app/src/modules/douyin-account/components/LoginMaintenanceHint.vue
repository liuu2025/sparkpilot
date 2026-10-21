<script setup lang="ts">
import { computed } from 'vue'
import type { components } from '@/shared/api/schema'
import { dateTime } from '@/shared/lib/format'

const props = defineProps<{
  maintenance?: components['schemas']['LoginMaintenance'] | null
  uid: string
  credentialStatus: string
  showAction?: boolean
}>()
const visible = computed(() => props.maintenance && !['invalid', 'mismatch'].includes(props.credentialStatus))
const stageName = computed(() => ({ first: '首次接入', second: '接入观察', routine: '常规维护' })[props.maintenance?.stage ?? 'routine'])
const message = computed(() => {
  const value = props.maintenance
  if (!value) return ''
  switch (value.state) {
    case 'completed': return `${stageName.value}：本阶段已完成手动登录，无需重复操作。`
    case 'quiet': return `最近手动登录：${dateTime(value.last_login_at, true)}`
    case 'processing': return '正在手动登录，成功保存凭证后更新维护状态。'
    case 'unknown': return '上次手动登录时间未记录，建议方便时手动重新登录一次。'
    case 'overdue': return `${stageName.value}：已超过建议日期（${dateTime(value.due_at, true)}），方便时可手动重新登录。`
    default: return `${stageName.value}：建议于 ${dateTime(value.due_at, true)} 前手动重新登录一次。`
  }
})
const actionVisible = computed(() => props.showAction && props.maintenance && ['suggested', 'overdue', 'unknown', 'processing'].includes(props.maintenance.state))
</script>

<template>
  <div v-if="visible" class="maintenance-note small" :data-state="maintenance?.state">
    <div class="maintenance-copy"><span class="maintenance-dot" aria-hidden="true" /><span>{{ message }}</span></div>
    <small v-if="maintenance && ['suggested', 'overdue', 'unknown'].includes(maintenance.state)">仅为维护建议，不影响任何功能。</small>
    <RouterLink v-if="actionVisible" :to="{ path: '/accounts/add', query: { relogin_uid: uid } }" class="maintenance-action">
      {{ maintenance?.state === 'processing' ? '继续登录 →' : '重新登录抖音号 →' }}
    </RouterLink>
  </div>
</template>

<style scoped>
.maintenance-note { display: grid; gap: 6px; padding: 10px 12px; border-radius: 10px; color: var(--muted); background: var(--surface-soft); line-height: 1.6; }
.maintenance-copy { display: flex; align-items: baseline; gap: 7px; overflow-wrap: anywhere; }
.maintenance-dot { flex: 0 0 6px; height: 6px; border-radius: 50%; background: currentColor; }
.maintenance-note small { padding-left: 13px; color: var(--muted); }
.maintenance-action { justify-self: start; margin-left: 13px; color: inherit; text-decoration: underline; text-underline-offset: 3px; }
.maintenance-note[data-state='suggested'] { color: var(--warning-text); background: var(--warning-bg); }
.maintenance-note[data-state='completed'] { color: var(--success-text); background: var(--success-bg); }
.maintenance-note[data-state='overdue'] { color: #985013; background: #fff0df; }
.maintenance-note[data-state='processing'] { color: #2869b8; background: #edf5ff; }
:global([data-theme='dark'] .maintenance-note[data-state='overdue']) { color: #ffc082; background: #49321c; }
:global([data-theme='dark'] .maintenance-note[data-state='processing']) { color: #91c5ff; background: #21364c; }
</style>
