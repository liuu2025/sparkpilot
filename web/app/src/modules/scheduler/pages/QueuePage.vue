<script setup lang="ts">
import { watch } from 'vue'
import { useRoute } from 'vue-router'
import { queueApi } from '../adapters/api'
import type { JobPage } from '../domain/types'
import { usePageQuery } from '@/shared/composables/usePageQuery'
import { useResource } from '@/shared/composables/useResource'
import { dateTime } from '@/shared/lib/format'
import { sourceName } from '@/modules/run-history/domain/types'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import PaginationBar from '@/shared/components/PaginationBar.vue'
const route = useRoute(),
  admin = !!route.meta.admin,
  query = usePageQuery(20)
const detailLink = (runID: string) => ({
  path: (admin ? '/admin' : '') + '/runs/' + runID,
  query: { return_to: route.fullPath },
})
const running = useResource(
  () => queueApi.list(admin, { status: 'running', limit: 10 }),
  { jobs: [], total: 0 } as JobPage,
  5000,
  undefined,
  { key: () => `queue:${admin ? 'admin' : 'user'}:running`, staleTime: 5_000 },
)
const waiting = useResource(
  () => queueApi.list(admin, { status: query.field('status', 'queued'), ...query.params.value }),
  { jobs: [], total: 0 } as JobPage,
  5000,
  undefined,
  {
    key: () => `queue:${admin ? 'admin' : 'user'}:waiting:${route.fullPath}`,
    staleTime: 5_000,
  },
)
watch(
  () => route.fullPath,
  () => waiting.load(),
)
</script>
<template>
  <div class="stack">
    <PageHeader
      :title="admin ? '全局任务队列' : '任务队列'"
      :back="admin ? '/admin' : '/me'"
      :back-label="admin ? undefined : '返回我的'"
      description="一次执行一个抖音号，其他任务按照进入队列的规则等待。"
    />
    <section class="panel stack">
      <div class="section-head">
        <h2>正在执行</h2>
        <span class="small muted">每5秒更新</span>
      </div>
      <StatePanel
        :loading="running.loading.value"
        :error="running.error.value"
        :empty="!running.data.value.jobs.length"
        text="当前没有正在执行的任务"
        @retry="running.load()"
      />
      <article v-for="job in running.data.value.jobs" :key="job.id" class="record-card">
        <div class="row between">
          <h3 class="break">{{ job.account_nickname }}</h3>
          <StatusBadge :status="job.status" />
        </div>
        <p class="small muted">
          {{ sourceName(job.source) }} · {{ dateTime(job.started_at) }} 开始
        </p>
        <p v-if="admin" class="small muted">归属 {{ job.owner_platform_account }}</p>
        <RouterLink v-if="job.run_id" :to="detailLink(job.run_id)" class="text-button">
          查看实时运行详情 →
        </RouterLink>
      </article>
    </section>
    <section class="panel stack">
      <div class="pills">
        <button
          v-for="(label, status) in {
            queued: '等待执行',
            completed: '已结束',
            cancelled: '已取消',
          }"
          :key="status"
          :class="{ active: query.field('status', 'queued') === status }"
          @click="query.set({ status })"
        >
          {{ label }}
        </button>
      </div>
      <StatePanel
        :loading="waiting.loading.value"
        :error="waiting.error.value"
        :empty="!waiting.data.value.jobs.length"
        text="当前分类没有任务"
        @retry="waiting.load()"
      />
      <article v-for="job in waiting.data.value.jobs" :key="job.id" class="record-card">
        <div class="row between">
          <h3 class="grow break">{{ job.account_nickname }}</h3>
          <StatusBadge :status="job.status" />
        </div>
        <p class="small muted">
          任务 #{{ job.id }} · {{ sourceName(job.source)
          }}<span v-if="job.queue_position"> · 队列位置 {{ job.queue_position }}</span>
        </p>
        <p class="small muted">
          进入队列：{{ dateTime(job.ready_at)
          }}<span v-if="admin"> · 归属 {{ job.owner_platform_account }}</span>
        </p>
        <p v-if="job.failure" class="notice error">{{ job.failure }}</p>
        <RouterLink v-if="job.run_id" :to="detailLink(job.run_id)" class="text-button">
          查看运行结果 →
        </RouterLink>
      </article>
      <PaginationBar
        :page="query.page.value"
        :size="query.size.value"
        :total="waiting.data.value.total"
        @change="(p) => query.set({ page: p }, false)"
        @resize="(s) => query.set({ size: s })"
      />
    </section>
  </div>
</template>
