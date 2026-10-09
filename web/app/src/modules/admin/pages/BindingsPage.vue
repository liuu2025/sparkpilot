<script setup lang="ts">
import { ref } from 'vue'
import { adminApi } from '../adapters/api'
import { useCollection } from '../application/useCollection'
import CollectionShell from '../components/CollectionShell.vue'
import { dateTime } from '@/shared/lib/format'
const { data, error, loading, load, query } = useCollection(async (p) => {
  const r = await adminApi.bindings(p)
  return { items: r.bindings, total: r.total }
}, 'admin:bindings')
const owner = ref(query.field('owner_account'))
const reason = (v?: string) =>
  ({
    user_unbound: '用户解绑',
    ownership_transferred: '归属转移',
    platform_account_cancelled: '平台账号注销',
    historical_migration: '历史数据迁移',
  })[v || ''] || '当前绑定'
</script>
<template>
  <CollectionShell
    title="抖音号归属历史"
    description="保留每次归属变化与注册周期，历史归属不会随转移变化。"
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
<form class="filter-bar" @submit.prevent="query.set({ owner_account: owner })">
        <input
          v-model="owner"
          class="search-field"
          aria-label="归属平台账号"
          placeholder="归属平台账号"
        ><button class="btn secondary">查询</button>
      </form>
</template
    >
    <div class="desktop-table table-scroll">
      <table class="data-table">
        <thead>
          <tr>
            <th>抖音号</th>
            <th>历史归属</th>
            <th>绑定时间 / 结束时间</th>
            <th>状态</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="b in data.items" :key="b.id">
            <td>
              <strong class="truncate-name">{{ b.identity.nickname }}</strong
              ><small>{{ b.identity.douyin_id }}</small>
            </td>
            <td>
              {{ b.owner_platform_account
              }}<small>注册周期 {{ b.owner_lifecycle_no }} · 归属记录 #{{ b.id }}</small>
            </td>
            <td>
              {{ dateTime(b.started_at, true)
              }}<small>{{ b.ended_at ? dateTime(b.ended_at, true) : '持续至今' }}</small>
            </td>
            <td>
              <span class="badge" :class="{ good: b.current }">{{
                b.current ? '当前绑定' : reason(b.end_reason)
              }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="mobile-records">
      <article v-for="b in data.items" :key="b.id" class="record-card">
        <div class="row between">
          <h3 class="grow break">{{ b.identity.nickname }}</h3>
          <span class="badge" :class="{ good: b.current }">{{
            b.current ? '当前绑定' : reason(b.end_reason)
          }}</span>
        </div>
        <p class="small muted break">
          抖音号 {{ b.identity.douyin_id }}<br>归属 {{ b.owner_platform_account }} · 注册周期
          {{ b.owner_lifecycle_no }} · 归属记录 #{{ b.id }}
        </p>
        <p class="small muted">
          {{ dateTime(b.started_at) }}<br>{{
            b.ended_at ? '结束于 ' + dateTime(b.ended_at) : '持续至今'
          }}
        </p>
      </article>
    </div>
  </CollectionShell>
</template>
