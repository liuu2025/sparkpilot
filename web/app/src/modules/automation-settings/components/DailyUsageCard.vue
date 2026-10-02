<script setup lang="ts">
import type { DailyUsage } from '../domain/usage'
import { metricText } from '../domain/usage'

defineProps<{ usage: DailyUsage }>()
</script>

<template>
  <section class="panel daily-usage-card" aria-labelledby="daily-usage-title">
    <div class="daily-usage-heading">
      <div>
        <h2 id="daily-usage-title">今日用量</h2>
        <p class="small muted">北京时间 {{ usage.local_date }}</p>
      </div>
      <p class="small muted">只读检查不占用以下额度</p>
    </div>
    <div class="daily-usage-grid">
      <div class="usage-metric">
        <strong>{{ metricText(usage.daily_targets) }}</strong>
        <span>发送对象</span>
        <small>定时发送与测试发送共享，失败不返还</small>
      </div>
      <div class="usage-metric">
        <strong>{{ metricText(usage.scheduled_runs) }}</strong>
        <span>定时发送</span>
        <small>每天最多两轮，修改时间不增加次数</small>
      </div>
      <div class="usage-metric">
        <strong>{{ metricText(usage.test_runs) }}</strong>
        <span>测试发送</span>
        <small>加入发送队列即计数</small>
      </div>
    </div>
  </section>
</template>
