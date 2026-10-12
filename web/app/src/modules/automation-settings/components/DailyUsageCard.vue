<script setup lang="ts">
import type { DailyUsage } from '../domain/usage'
import { metricText } from '../domain/usage'
import type { QuotaStatus } from '@/modules/subscription/domain/types'

defineProps<{ usage: DailyUsage; quota: QuotaStatus | null }>()
</script>

<template>
  <section class="panel daily-usage-card" aria-labelledby="daily-usage-title">
    <div class="daily-usage-heading">
      <div>
        <h2 id="daily-usage-title">今日发送与额度</h2>
        <p class="small muted">北京时间 {{ usage.local_date }}</p>
      </div>
      <RouterLink class="text-button small" to="/subscription">查看额度明细 →</RouterLink>
    </div>
    <div class="daily-usage-grid">
      <div class="usage-metric">
        <strong>{{ usage.douyin_targets_used }} 条</strong>
        <span>本抖音号今日已发送</span>
        <small>用于查看本抖音号今天的发送数量，不是本抖音号独立额度</small>
      </div>
      <div class="usage-metric">
        <strong>{{ quota ? `${quota.daily_used}/${quota.daily_limit}` : metricText(usage.daily_targets) }}</strong>
        <span>账号共享今日免费额度</span>
        <small>剩余 {{ quota?.daily_remaining ?? usage.daily_targets.remaining ?? 0 }} 条，全部抖音号共享</small>
      </div>
      <div class="usage-metric">
        <strong>{{ quota?.permanent_remaining ?? 0 }} 条</strong>
        <span>账号共享永久额度</span>
        <small>免费额度用完后自动扣减，套餐到期也不会清零</small>
      </div>
    </div>
  </section>
</template>
