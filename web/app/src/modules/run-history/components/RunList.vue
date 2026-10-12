<script setup lang="ts">
import { useRoute } from 'vue-router'
import type { Run } from '../domain/types'
import { displayRunStatus, sourceName } from '../domain/types'
import { dateTime, duration } from '@/shared/lib/format'
import StatusBadge from '@/shared/components/StatusBadge.vue'
defineProps<{ runs: Run[]; admin: boolean }>()
const route = useRoute()
const link = (id: string, admin: boolean) => ({
  path: (admin ? '/admin' : '') + '/runs/' + id,
  query: { return_to: route.fullPath },
})
</script>
<template>
  <div class="desktop-table table-scroll" data-scroll-container>
    <table class="data-table">
      <thead>
        <tr>
          <th class="time-col">执行时间 / 任务</th>
          <th>{{ admin ? '账号归属' : '抖音号' }}</th>
          <th class="result-col">本轮结果</th>
          <th class="status-col">状态 / 耗时</th>
          <th class="action-col" />
        </tr>
      </thead>
      <tbody>
        <tr v-for="run in runs" :key="run.id">
          <td>
            {{ dateTime(run.started_at || run.created_at, true)
            }}<small>{{ sourceName(run.source) }}</small>
          </td>
          <td>
            <strong class="truncate-name">{{ run.account_nickname || '抖音账号' }}</strong
            ><small>{{ run.account_douyin_id || '抖音号未记录' }}</small
            ><small v-if="admin"
              >归属 {{ run.owner_platform_account
              }}{{ run.owner_state === 'cancelled' ? ' · 已注销' : '' }}</small
            >
          </td>
          <td>
            <span>选中 {{ run.selected_target_count }}</span
            ><small
              >{{ run.mode === 'dry_run' ? '检查通过' : '成功' }} {{ run.verified_count }} · 失败
              {{ run.failed_count }}</small
            ><small v-if="run.unknown_count">结果未知 {{ run.unknown_count }}</small
            ><small
              >快速 {{ run.method_counts.fast_scan }} · 兜底
              {{ run.method_counts.precise_fallback }}</small
            >
          </td>
          <td>
            <StatusBadge :status="displayRunStatus(run)" /><small>{{
              duration(run.timing.total_elapsed_ms)
            }}</small>
          </td>
          <td class="action-col">
            <RouterLink
              :to="link(run.id, admin)"
              class="text-button"
              :aria-label="'查看' + (run.display_id || run.id)"
            >
              查看
            </RouterLink>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div class="mobile-records">
    <article v-for="run in runs" :key="run.id" class="record-card">
      <div class="row between">
        <div class="grow">
          <h3 class="truncate-name">{{ run.account_nickname || '抖音账号' }}</h3>
          <p class="small muted break">{{ run.account_douyin_id }}</p>
        </div>
        <StatusBadge :status="displayRunStatus(run)" />
      </div>
      <p v-if="admin" class="small muted">
        归属平台账号 {{ run.owner_platform_account
        }}{{ run.owner_state === 'cancelled' ? ' · 已注销' : '' }}
      </p>
      <p class="record-date">
        {{ dateTime(run.started_at || run.created_at, true) }} · {{ sourceName(run.source) }}
      </p>
      <div class="metric-inline">
        <span
          >选中<b>{{ run.selected_target_count }}</b></span
        ><span
          >{{ run.mode === 'dry_run' ? '检查通过' : '成功'
          }}<b class="success-text">{{ run.verified_count }}</b></span
        ><span
          >失败<b :class="{ 'danger-text': run.failed_count > 0 }">{{ run.failed_count }}</b></span
        ><span v-if="run.unknown_count"
          >未知<b>{{ run.unknown_count }}</b></span
        >
      </div>
      <div class="record-foot">
        <span
          >快速 {{ run.method_counts.fast_scan }} · 兜底 {{ run.method_counts.precise_fallback }} ·
          {{ duration(run.timing.total_elapsed_ms) }}</span
        ><RouterLink :to="link(run.id, admin)" :aria-label="'查看' + (run.display_id || run.id)">
          详情 →
        </RouterLink>
      </div>
    </article>
  </div>
</template>
