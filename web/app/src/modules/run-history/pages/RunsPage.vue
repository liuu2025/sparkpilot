<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { SlidersHorizontal, RefreshCw, Clock3 } from 'lucide-vue-next'
import { useRuns } from '../application/useRuns'
import RunSummary from '../components/RunSummary.vue'
import RunList from '../components/RunList.vue'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import PaginationBar from '@/shared/components/PaginationBar.vue'
const route = useRoute(),
  admin = !!route.meta.admin
const { data, error, loading, load, query } = useRuns(admin)
const open = ref(false),
  search = ref(query.field('query'))
const draft = ref({
  status: query.field('status'),
  source: query.field('source'),
  owner_account: query.field('owner_account'),
  method: query.field('method'),
  has_failures: query.field('has_failures'),
  from: query.field('from'),
  to: query.field('to'),
})
const days = computed(() => query.field('days', admin ? '1' : '7'))
const accountScope = computed(() =>
  admin && query.field('scope') === 'account' ? query.field('owner_account').trim() : '',
)
const pageTitle = computed(() =>
  admin ? (accountScope.value ? '账号运行记录' : '全部运行记录') : '运行记录',
)
const pageDescription = computed(() => {
  if (!admin) return '仅查看当前抖音号的运行结果。'
  if (accountScope.value) return `仅查看平台账号 ${accountScope.value} 管理的所有抖音号运行记录。`
  return '查看全部平台账号的所有抖音号运行结果与历史归属。'
})
const accountReturnTarget = computed(() => {
  const requested = query.field('account_return_to')
  return requested.split('?')[0] === '/admin/users' ? requested : '/admin/users'
})
const backTarget = computed(() =>
  admin
    ? accountScope.value
      ? accountReturnTarget.value
      : '/admin'
    : query.field('douyin_uid')
      ? '/accounts/' + encodeURIComponent(query.field('douyin_uid'))
      : '/accounts',
)
async function apply() {
  await query.set({
    ...draft.value,
    ...(accountScope.value ? { owner_account: accountScope.value, scope: 'account' } : {}),
  })
  open.value = false
}
async function reset() {
  draft.value = {
    status: '',
    source: '',
    owner_account: accountScope.value,
    method: '',
    has_failures: '',
    from: '',
    to: '',
  }
  search.value = ''
  await query.set({
    ...draft.value,
    query: '',
    days: admin ? '1' : '7',
    scope: accountScope.value ? 'account' : undefined,
  })
}
</script>
<template>
  <PageHeader
    :title="pageTitle"
    :back="backTarget"
    :back-label="accountScope ? '返回平台账号' : undefined"
    :description="pageDescription"
  >
    <RouterLink class="btn secondary" :to="admin ? '/admin/queue' : '/queue'">
      <Clock3 :size="17" />任务队列
    </RouterLink>
  </PageHeader>
  <RunSummary :summary="data.summary" :admin="admin" />
  <section class="records-panel panel">
    <div class="records-top">
      <div class="filter-bar">
        <form class="search-field" @submit.prevent="query.set({ query: search })">
          <label class="sr-only" for="run-search">搜索运行编号、昵称或抖音号</label
          ><input
            id="run-search"
            v-model="search"
            type="search"
            placeholder="搜索编号、昵称、抖音号"
            enterkeyhint="search"
          >
        </form>
        <button class="btn secondary" :aria-expanded="open" @click="open = !open">
          <SlidersHorizontal :size="17" /><span>筛选</span>
</button
        ><button class="icon-btn" aria-label="刷新记录" :disabled="loading" @click="load()">
          <RefreshCw :size="17" :class="{ spin: loading }" />
        </button>
      </div>
      <div class="pills">
        <button
          v-for="(label, period) in { 1: '今天', 7: '近7天', 30: '近30天', 0: '全部时间' }"
          :key="period"
          :class="{ active: days === String(period) && !query.field('from') && !query.field('to') }"
          @click="query.set({ days: String(period), from: undefined, to: undefined })"
        >
          {{ label }}
        </button>
      </div>
      <p class="subtle-note">
        统计范围：{{
          query.field('from') || query.field('to')
            ? (query.field('from') || '起始') + ' 至 ' + (query.field('to') || '现在')
            : days === '0'
              ? '全部时间'
              : days === '1'
                ? '今天（北京时间）'
                : '最近' + days + '天（北京时间）'
        }}<span v-if="query.field('douyin_uid')"> · 已限定抖音号</span>
      </p>
      <form v-if="open" class="filter-panel" @submit.prevent="apply">
        <label class="field"
          >任务状态<select v-model="draft.status">
            <option value="">全部状态</option>
            <option value="completed">已完成</option>
            <option value="completed_recovered">已完成（发生过恢复）</option>
            <option value="completed_with_errors">部分异常</option>
            <option value="aborted">已中止</option>
            <option value="running_fast_scan">快速扫描中</option>
            <option value="running_precise_fallback">精确兜底中</option>
          </select></label
        ><label class="field"
          >触发方式<select v-model="draft.source">
            <option value="">全部方式</option>
            <option value="scheduled">定时发送</option>
            <option value="test">测试发送</option>
            <option v-if="admin" value="dry_run">管理员只读检查</option>
          </select></label
        ><label v-if="admin && !accountScope" class="field"
          >归属平台账号<input
            v-model="draft.owner_account"
            inputmode="numeric"
            placeholder="例如 100000"></label
        ><label class="field"
          >包含处理方式<select v-model="draft.method">
            <option value="">不限</option>
            <option value="direct_open">直开切换</option>
            <option value="scroll_click_fallback">滚动兜底</option>
            <option value="fast_scan">快速扫描（历史）</option>
            <option value="precise_fallback">精确兜底（历史）</option>
          </select></label
        ><label class="field">起始日期<input v-model="draft.from" type="date"></label
        ><label class="field"
          >结束日期<input v-model="draft.to" type="date" :min="draft.from || undefined"></label
        ><label class="check-label"
          ><input
            v-model="draft.has_failures"
            type="checkbox"
            true-value="true"
            false-value=""
          >只看包含异常的运行</label
        >
        <div class="form-actions">
          <button type="button" class="btn secondary" @click="reset">重置</button
          ><button class="btn">应用筛选</button>
        </div>
      </form>
    </div>
    <StatePanel
      :loading="loading"
      :error="error"
      :empty="!data.runs.length"
      text="当前筛选范围内没有运行记录"
      @retry="load()"
    />
    <RunList v-if="!loading && !error" :runs="data.runs" :admin="admin" />
    <PaginationBar
      :page="query.page.value"
      :size="query.size.value"
      :total="data.total"
      @change="(value) => query.set({ page: value }, false)"
      @resize="(value) => query.set({ size: value })"
    />
  </section>
</template>
