<script setup lang="ts">
import type { Target } from '../domain/types'
import { dateTime, duration } from '@/shared/lib/format'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import ErrorEvidence from '@/shared/components/ErrorEvidence.vue'
defineProps<{ targets: Target[] }>()
</script>
<template>
  <div class="target-list">
    <article
      v-for="(target, index) in targets"
      :key="target.snapshot_index ?? index"
      class="target-card"
    >
      <div class="row between">
        <h3 class="grow break">{{ target.display_name || '名称未获取' }}</h3>
        <StatusBadge :status="target.status" />
      </div>
      <div class="meta">
        <span>{{ target.conversation_type === 2 ? '群聊' : '私聊' }}</span
        ><span>{{
          target.locate_method === 'direct_open'
            ? '直开切换'
            : target.locate_method === 'scroll_click_fallback'
              ? '滚动兜底'
              : target.locate_method === 'precise_fallback'
                ? '精确兜底'
                : target.locate_method === 'fast_scan'
                  ? '快速扫描'
                  : '尚未定位'
        }}</span
        ><span>定位 {{ target.locate_attempts }} 次</span
        ><span>耗时 {{ duration(target.timing.total_elapsed_ms) }}</span>
      </div>
      <p v-if="target.sent_at" class="small muted" style="margin-top: 8px">
        实际发送：{{ dateTime(target.sent_at) }}
      </p>
      <p v-else-if="target.failed_at" class="small muted" style="margin-top: 8px">
        结束时间：{{ dateTime(target.failed_at) }}
      </p>
      <ErrorEvidence :errors="target.errors" />
    </article>
  </div>
</template>
