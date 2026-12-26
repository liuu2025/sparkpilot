<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import { usePageQuery } from '@/shared/composables/usePageQuery'
import { useResource } from '@/shared/composables/useResource'
import { runsApi } from '../adapters/api'
import type { Run, TargetPage } from '../domain/types'
import { finished } from '../domain/types'
import RunOverview from '../components/RunOverview.vue'
import TargetList from '../components/TargetList.vue'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import PaginationBar from '@/shared/components/PaginationBar.vue'
const route = useRoute(),
  admin = !!route.meta.admin,
  id = String(route.params.id),
  query = usePageQuery(30)
const backTarget = computed(() => {
  const requested = String(route.query.return_to || '')
  const requestedPath = requested.split('?')[0]
  const allowed = admin ? ['/admin/runs', '/admin/queue'] : ['/runs', '/queue']
  return allowed.includes(requestedPath) ? requested : admin ? '/admin/runs' : '/runs'
})
const backLabel = computed(() => {
  if (backTarget.value.split('?')[0].endsWith('/queue')) return '返回任务队列'
  return backTarget.value.includes('scope=account') ? '返回账号运行记录' : '返回运行记录'
})
const run = useResource(
  () => runsApi.detail(admin, id),
  null as Run | null,
  4000,
  (value) => !value || !finished(value.status),
  {
    key: `run:${admin ? 'admin' : 'user'}:${id}`,
    staleTime: 4_000,
    cacheTime: 30 * 60 * 1000,
  },
)
const targets = useResource(
  () => runsApi.targets(admin, id, { ...query.params.value, group: query.field('group') }),
  { targets: [], total: 0, limit: 30, offset: 0 } as TargetPage,
  0,
  undefined,
  {
    key: () => `run-targets:${admin ? 'admin' : 'user'}:${id}:${route.fullPath}`,
    staleTime: 15_000,
    cacheTime: 30 * 60 * 1000,
  },
)
watch(
  () => route.fullPath,
  () => targets.load(),
)
watch(
  () => run.data.value?.last_progress_at,
  (value, prev) => {
    if (prev && value && !run.loading.value && (run.data.value?.selected_target_count || 0) > 0) {
      void targets.load(true)
    }
  },
)
watch(
  () => run.data.value?.status,
  (value, prev) => {
    if (prev && value && value !== prev && finished(value)) void targets.load(true)
  },
)
</script>
<template>
  <div class="stack">
    <PageHeader
      :title="(run.data.value?.account_nickname || '抖音号') + ' · 运行详情'"
      :back="backTarget"
      :back-label="backLabel"
      description="查看本次运行的处理路径、发送结果与错误现场。"
    />
    <StatePanel :loading="run.loading.value" :error="run.error.value" @retry="run.load()" />
    <RunOverview v-if="run.data.value && !run.error.value" :run="run.data.value" :admin="admin" />
    <section v-if="run.data.value" class="panel stack">
      <div class="section-head">
        <h2>发送对象</h2>
        <span class="small muted">按本轮执行顺序</span>
      </div>
      <div class="pills">
        <button
          v-for="(name, group) in {
            '': '全部',
            success: run.data.value.mode === 'dry_run' ? '检查通过' : '成功',
            failed: '失败',
            unknown: '结果未知',
            pending: '待处理',
            skipped: '额度未选',
          }"
          :key="group"
          :class="{ active: query.field('group') === group }"
          @click="query.set({ group: String(group) })"
        >
          {{ name }}
        </button>
      </div>
      <StatePanel
        :loading="targets.loading.value"
        :error="targets.error.value"
        :empty="!targets.data.value.targets.length"
        text="当前分类没有对象"
        @retry="targets.load()"
      /><TargetList
        v-if="!targets.loading.value && !targets.error.value"
        :targets="targets.data.value.targets"
      />
      <PaginationBar
        :page="query.page.value"
        :size="query.size.value"
        :total="targets.data.value.total"
        @change="(value) => query.set({ page: value }, false)"
        @resize="(value) => query.set({ size: value })"
      />
    </section>
  </div>
</template>
