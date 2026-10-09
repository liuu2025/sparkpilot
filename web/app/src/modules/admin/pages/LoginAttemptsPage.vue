<script setup lang="ts">
import { ref } from 'vue'
import { adminApi } from '../adapters/api'
import { useCollection } from '../application/useCollection'
import type { LoginAttempt } from '../domain/types'
import CollectionShell from '../components/CollectionShell.vue'
import ErrorEvidence from '@/shared/components/ErrorEvidence.vue'
import { dateTime, duration } from '@/shared/lib/format'

const { data, error, loading, load, query } = useCollection(async (params) => {
  const result = await adminApi.loginAttempts(params)
  return { items: result.attempts, total: result.total }
}, 'admin:login-attempts')
const owner = ref(query.field('owner_account'))
const state = ref(query.field('status'))
const statusNames: Record<string, string> = {
  starting: '正在准备登录环境',
  waiting_qr: '等待扫码',
  waiting_verification: '等待手机确认',
  waiting_sms: '等待短信验证码',
  identifying: '正在识别抖音号',
  verifying_storage: '正在保存登录凭证',
  logged_in: '添加成功',
  failed: '添加失败',
  cancelled: '已取消',
  expired: '已超时',
}
const resultNames: Record<string, string> = {
  initial_bind: '首次绑定',
  rebind: '重新绑定',
  transfer: '归属转移',
  credential_updated: '更新登录凭证',
}
function statusText(attempt: LoginAttempt) {
  return statusNames[attempt.status] || '状态未知'
}
function elapsed(attempt: LoginAttempt) {
  const end = attempt.finished_at || attempt.updated_at
  return duration(Math.max(0, new Date(end).getTime() - new Date(attempt.created_at).getTime()))
}
function tone(attempt: LoginAttempt) {
  if (attempt.status === 'logged_in') return 'good'
  if (['failed', 'cancelled', 'expired'].includes(attempt.status)) return 'warning'
  return ''
}
</script>

<template>
  <CollectionShell
    title="添加抖音号记录"
    description="查看全部用户的添加过程、结果与错误现场；敏感登录数据不会保存在这里。"
    :loading="loading"
    :error="error"
    :total="data.total"
    :page="query.page.value"
    :size="query.size.value"
    @reload="load()"
    @page="(value) => query.set({ page: value }, false)"
    @size="(value) => query.set({ size: value })"
  >
    <template #filters>
      <form
        class="filter-bar wrap"
        @submit.prevent="query.set({ owner_account: owner, status: state })"
      >
        <input
          v-model="owner"
          class="search-field"
          inputmode="numeric"
          placeholder="归属平台账号"
          aria-label="归属平台账号"
        >
        <select v-model="state" aria-label="添加状态" style="max-width: 190px">
          <option value="">全部状态</option>
          <option value="logged_in">添加成功</option>
          <option value="failed">添加失败</option>
          <option value="cancelled">已取消</option>
          <option value="expired">已超时</option>
          <option value="waiting_qr">等待扫码</option>
          <option value="waiting_verification">等待手机确认</option>
          <option value="waiting_sms">等待短信验证码</option>
          <option value="identifying">正在识别抖音号</option>
          <option value="verifying_storage">正在保存登录凭证</option>
        </select>
        <button class="btn secondary">查询</button>
      </form>
    </template>

    <div class="desktop-table table-scroll">
      <table class="data-table">
        <thead>
          <tr>
            <th>开始时间 / 耗时</th>
            <th>平台账号</th>
            <th>状态 / 结果</th>
            <th>识别到的抖音号</th>
            <th>过程说明 / 错误</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="attempt in data.items" :key="attempt.id">
            <td>{{ dateTime(attempt.created_at, true) }}<small>耗时 {{ elapsed(attempt) }}</small></td>
            <td>{{ attempt.owner_platform_account }}<small>注册周期 {{ attempt.owner_lifecycle_no }}</small></td>
            <td>
              <span class="badge" :class="tone(attempt)">{{ statusText(attempt) }}</span>
              <small v-if="attempt.result_type">{{ resultNames[attempt.result_type] || '登录凭证已更新' }}</small>
            </td>
            <td>
              <template v-if="attempt.identity">
                <strong class="truncate-name">{{ attempt.identity.nickname }}</strong>
                <small>{{ attempt.identity.douyin_id }}</small>
              </template>
              <span v-else class="muted small">尚未识别</span>
            </td>
            <td>
              <p
                v-if="attempt.message && (!attempt.error || attempt.message !== attempt.error.message)"
                class="attempt-message"
              >
                {{ attempt.message }}
              </p>
              <ErrorEvidence v-if="attempt.error" :errors="[attempt.error]" />
              <span v-else-if="!attempt.message" class="muted small">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="mobile-records">
      <article v-for="attempt in data.items" :key="attempt.id" class="record-card">
        <div class="row between">
          <h3>{{ attempt.owner_platform_account }}</h3>
          <span class="badge" :class="tone(attempt)">{{ statusText(attempt) }}</span>
        </div>
        <p class="small muted">
          {{ dateTime(attempt.created_at) }} · 耗时 {{ elapsed(attempt) }} · 注册周期
          {{ attempt.owner_lifecycle_no }}
        </p>
        <p v-if="attempt.identity" class="small break">
          {{ attempt.identity.nickname }} · 抖音号 {{ attempt.identity.douyin_id }}
        </p>
        <p v-if="attempt.result_type" class="small muted">
          结果：{{ resultNames[attempt.result_type] || '登录凭证已更新' }}
        </p>
        <p
          v-if="attempt.message && (!attempt.error || attempt.message !== attempt.error.message)"
          class="attempt-message small"
        >
          {{ attempt.message }}
        </p>
        <ErrorEvidence v-if="attempt.error" :errors="[attempt.error]" />
      </article>
    </div>
  </CollectionShell>
</template>

<style scoped>
.attempt-message {
  margin: 0;
  max-width: 360px;
  overflow-wrap: anywhere;
}
</style>
