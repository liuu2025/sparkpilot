<script setup lang="ts">
import type { Summary } from '../domain/types'
import { hasModernMethods } from '../domain/types'
defineProps<{ summary: Summary; admin?: boolean }>()
</script>
<template>
  <div class="summary-grid">
    <div class="summary-tile accent">
      <span class="label">运行任务</span><strong>{{ summary.total.toLocaleString() }}</strong
      ><small>当前筛选范围内全部记录</small>
    </div>
    <div class="summary-tile">
      <span class="label">已完成 / 恢复后完成</span
      ><strong
        >{{ summary.completed }} <span class="muted">/</span> {{ summary.recovered }}</strong
      ><small>异常或中止 {{ summary.with_errors }} · 执行中 {{ summary.active }}</small>
    </div>
    <div class="summary-tile">
      <span class="label">发送成功 / 失败</span
      ><strong
        ><span class="success-text">{{ summary.success }}</span> <span class="muted">/</span>
        {{ summary.failed }}</strong
      ><small>
        结果未知 {{ summary.unknown }}<template v-if="admin"> · 检查通过 {{ summary.dry_verified
        }}<span v-if="summary.dry_failed"> / 失败 {{ summary.dry_failed }}</span></template>
      </small>
    </div>
    <div class="summary-tile">
      <template v-if="hasModernMethods(summary)">
        <span class="label">直开切换 / 滚动兜底</span
        ><strong
          >{{ summary.direct_open || 0 }} <span class="muted">/</span>
          {{ summary.scroll_click_fallback || 0 }}</strong
        ><small>
          按最终处理路径<template v-if="summary.fast_scan || summary.precise_fallback">
            · 历史 {{ summary.fast_scan }}/{{ summary.precise_fallback }}</template
          ><span v-if="admin">，含只读检查</span>
        </small>
      </template>
      <template v-else>
        <span class="label">快速扫描 / 精确兜底</span
        ><strong
          >{{ summary.fast_scan }} <span class="muted">/</span> {{ summary.precise_fallback }}</strong
        ><small>按最终处理路径<span v-if="admin">，包含管理员只读检查</span></small>
      </template>
    </div>
  </div>
</template>
