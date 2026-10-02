<script setup lang="ts">
import { ref } from 'vue'
import { adminApi } from '../adapters/api'
import { useCollection } from '../application/useCollection'
import CollectionShell from '../components/CollectionShell.vue'
import { dateTime } from '@/shared/lib/format'
const { data, error, loading, load, query } = useCollection(async (p) => {
  const r = await adminApi.audit(p)
  return { items: r.records, total: r.total }
})
const target = ref(query.field('target_account'))
const names: Record<string, string> = {
  platform_user_disabled: '禁用平台账号',
  platform_user_enabled: '恢复平台账号',
  admin_update_settings: '协助修改发送设置',
  admin_set_automatic: '协助修改自动发送',
  reset_test_usage: '重置测试次数',
  real_sending_enabled: '启用发送器',
  real_sending_disabled: '暂停发送器',
  grant_subscription: '发放套餐',
}
</script>
<template>
  <CollectionShell
    title="管理员操作审计"
    description="查看管理员、操作对象与具体变更。"
    :loading="loading"
    :error="error"
    :total="data.total"
    :page="query.page.value"
    :size="query.size.value"
    @reload="load()"
    @page="(v) => query.set({ page: v }, false)"
    @size="(v) => query.set({ size: v })"
  >
    <template #filters
      >
<form class="filter-bar" @submit.prevent="query.set({ target_account: target })">
        <input
          v-model="target"
          class="search-field"
          aria-label="操作对象账号"
          placeholder="操作对象平台账号"
        ><button class="btn secondary">查询</button>
      </form>
</template
    >
    <div class="desktop-table table-scroll">
      <table class="data-table">
        <thead>
          <tr>
            <th>操作时间</th>
            <th>操作 / 对象</th>
            <th>操作人</th>
            <th>详情</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in data.items" :key="a.id">
            <td>{{ dateTime(a.created_at, true) }}</td>
            <td>
              {{ names[a.action] || a.action
              }}<small>{{ a.target_platform_account || '系统' }} {{ a.douyin_nickname }}</small>
            </td>
            <td>{{ a.actor_platform_account }}</td>
            <td>
              <details v-if="a.details">
                <summary class="text-button">展开详情</summary>
                <pre class="audit-json">{{ JSON.stringify(a.details, null, 2) }}</pre>
              </details>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="mobile-records">
      <article v-for="a in data.items" :key="a.id" class="record-card">
        <h3 class="break">{{ names[a.action] || a.action }}</h3>
        <p class="small muted">
          {{ dateTime(a.created_at) }}<br>操作人 {{ a.actor_platform_account }} · 对象
          {{ a.target_platform_account || '系统' }}
        </p>
        <p v-if="a.douyin_nickname" class="small break">{{ a.douyin_nickname }}</p>
        <details v-if="a.details">
          <summary class="text-button">操作详情</summary>
          <pre class="audit-json">{{ JSON.stringify(a.details, null, 2) }}</pre>
        </details>
      </article>
    </div>
  </CollectionShell>
</template>
<style scoped>
.audit-json {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
  font-size: 12px;
  font-family: inherit;
  color: var(--muted);
  max-height: 300px;
  overflow: auto;
}
</style>
