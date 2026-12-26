<script setup lang="ts">
import type { Run } from '../domain/types'
import { dateTime, duration } from '@/shared/lib/format'
import { displayRunStatus, hasModernMethods, sourceName } from '../domain/types'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import ErrorEvidence from '@/shared/components/ErrorEvidence.vue'
defineProps<{ run: Run; admin: boolean }>()
</script>
<template>
  <section class="panel stack">
    <div class="row between wrap">
      <StatusBadge :status="displayRunStatus(run)" /><span class="small muted mono">{{
        run.display_id || run.id
      }}</span>
    </div>
    <div class="detail-summary">
      <div class="detail-stat">
        <div class="stat-value">
          {{ run.snapshot_target_count }} / {{ run.selected_target_count }} /
          {{ run.skipped_daily_limit_count }}
        </div>
        <p class="stat-label">本轮目标 / 本轮选中 / 额度未选</p>
      </div>
      <div class="detail-stat">
        <template v-if="hasModernMethods(run.method_counts)">
          <div class="stat-value">
            {{ run.selected_target_count }} / {{ run.method_counts.direct_open || 0 }} /
            {{ run.method_counts.scroll_click_fallback || 0 }}
          </div>
          <p class="stat-label">本轮选中 / 直开切换 / 滚动兜底</p>
        </template>
        <template v-else>
          <div class="stat-value">
            {{ run.selected_target_count }} / {{ run.method_counts.precise_fallback }} /
            {{ run.method_counts.fast_scan }}
          </div>
          <p class="stat-label">本轮选中 / 精确兜底 / 快速扫描</p>
        </template>
      </div>
      <div class="detail-stat">
        <div class="stat-value">
          <span class="success-text">{{ run.verified_count }}</span> /
          <span :class="{ 'danger-text': run.failed_count > 0 }">{{ run.failed_count }}</span>
        </div>
        <p class="stat-label">
          {{ run.mode === 'dry_run' ? '检查通过' : '发送成功' }} /
          {{ run.mode === 'dry_run' ? '检查失败' : '发送失败' }}
        </p>
      </div>
    </div>
    <div
      v-if="run.unknown_count || run.pending_count || run.method_counts.not_started"
      class="notice warning"
    >
      结果未知 {{ run.unknown_count }} · 待处理 {{ run.pending_count }} · 未进入处理方式
      {{ run.method_counts.not_started }}。结果未知不会自动补发。
    </div>
    <div class="time-strip">
      <span>页面就绪 {{ duration(run.timing.page_ready_elapsed_ms) }}</span
      ><span>读取列表 {{ duration(run.timing.snapshot_elapsed_ms) }}</span
      ><span>目标处理 {{ duration(run.timing.processing_elapsed_ms) }}</span
      ><span>总耗时 {{ duration(run.timing.total_elapsed_ms) }}</span>
    </div>
    <details>
      <summary class="text-button">任务与时间详情</summary>
      <dl class="info-grid">
        <div>
          <dt>触发方式</dt>
          <dd>{{ sourceName(run.source) }}</dd>
        </div>
        <div>
          <dt>抖音号</dt>
          <dd>{{ run.account_douyin_id || '—' }}</dd>
        </div>
        <div>
          <dt>创建时间</dt>
          <dd>{{ dateTime(run.created_at) }}</dd>
        </div>
        <div>
          <dt>开始 / 完成</dt>
          <dd>{{ dateTime(run.started_at) }}<br>{{ dateTime(run.finished_at) }}</dd>
        </div>
        <template v-if="admin"
          >
<div>
            <dt>历史归属平台账号</dt>
            <dd>
              {{ run.owner_platform_account
              }}{{ run.owner_state === 'cancelled' ? ' · 已注销' : '' }}
            </dd>
          </div>
          <div>
            <dt>注册周期 / 归属记录</dt>
            <dd>{{ run.owner_lifecycle_no }} / #{{ run.binding_id }}</dd>
          </div>
</template
        >
      </dl>
    </details>
    <p v-if="run.limit_message" class="notice">{{ run.limit_message }}</p>
    <ErrorEvidence :errors="run.errors" />
  </section>
</template>
