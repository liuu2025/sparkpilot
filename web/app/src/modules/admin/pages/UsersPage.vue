<script setup lang="ts">
import { ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { adminApi } from '../adapters/api'
import { useCollection } from '../application/useCollection'
import type { PlatformUser } from '../domain/types'
import CollectionShell from '../components/CollectionShell.vue'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import { dateTime, errorText } from '@/shared/lib/format'
import { subscriptionSummaryText } from '@/modules/subscription/domain/summary'
const route = useRoute()
const { data, error, loading, load, query } = useCollection(async (p) => {
  const result = await adminApi.users(p)
  return { items: result.users, total: result.total }
}, 'admin:users')
const search = ref(query.field('query')),
  state = ref(query.field('status')),
  busy = ref('')
async function change(user: PlatformUser) {
  try {
    let reason = ''
    if (user.status === 'active') {
      const result = await ElMessageBox.prompt(
        '填写禁用原因。禁用将撤销登录会话并停止新任务。',
        '禁用账号 ' + user.account,
        {
          confirmButtonText: '禁用',
          cancelButtonText: '取消',
          inputValidator: (v) => !!v?.trim() || '请填写原因',
        },
      )
      reason = result.value
    } else
      await ElMessageBox.confirm('恢复该平台账号的登录与使用权限？', '恢复账号', {
        confirmButtonText: '恢复',
        cancelButtonText: '取消',
      })
    busy.value = user.account
    await adminApi.status(user.account, user.status === 'active' ? 'disabled' : 'active', reason)
    await load()
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorText(e))
  } finally {
    busy.value = ''
  }
}
</script>
<template>
  <CollectionShell
    title="平台账号"
    description="查看账号、管理状态和当前绑定的抖音号。"
    :loading="loading"
    :error="error"
    :total="data.total"
    :page="query.page.value"
    :size="query.size.value"
    @reload="load()"
    @page="(v) => query.set({ page: v }, false)"
    @size="(v) => query.set({ size: v })"
  >
    <template #filters>
      <form class="filter-bar wrap" @submit.prevent="query.set({ query: search, status: state })">
        <input
          v-model="search"
          class="search-field"
          placeholder="搜索平台账号"
          inputmode="numeric"
          aria-label="平台账号"
        ><select v-model="state" style="max-width: 150px" aria-label="账号状态">
          <option value="">全部状态</option>
          <option value="active">正常</option>
          <option value="disabled">已禁用</option>
          <option value="cancelled">已注销</option>
</select
        ><button class="btn secondary">查询</button>
      </form>
    </template>
    <div class="desktop-table table-scroll">
      <table class="data-table">
        <thead>
          <tr>
            <th>平台账号</th>
            <th>抖音号 / 注册时间</th>
            <th>状态</th>
            <th>套餐</th>
            <th>永久额度</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="user in data.items" :key="user.account">
            <td>
              <strong>{{ user.account }}</strong
              ><small
                >{{ user.role === 'admin' ? '管理员' : '普通用户' }} · 注册周期
                {{ user.lifecycle_no }}</small
              >
            </td>
            <td>
              {{ user.douyin_account_count }} 个<small>{{ dateTime(user.created_at, true) }}</small>
            </td>
            <td>
              <StatusBadge
                :status="user.status"
                :label="user.status === 'cancelled' ? '已注销' : undefined"
              /><small>{{ user.disabled_reason }}</small>
            </td>
            <td>
              <span class="small">{{ subscriptionSummaryText(user.subscription) }}</span>
            </td>
            <td>
              <strong>{{ user.permanent_quota_remaining }}</strong> 条
            </td>
            <td>
              <RouterLink
                :to="{ path: '/admin/accounts', query: { owner_account: user.account } }"
                class="text-button"
              >
                抖音号
              </RouterLink>
              ·
              <RouterLink
                :to="{
                  path: '/admin/runs',
                  query: {
                    owner_account: user.account,
                    scope: 'account',
                    days: '0',
                    account_return_to: route.fullPath,
                  },
                }"
                class="text-button"
              >
                账号运行记录
</RouterLink
              ><button
                v-if="user.role !== 'admin' && user.status !== 'cancelled'"
                class="text-button danger"
                style="display: block"
                :disabled="!!busy"
                @click="change(user)"
              >
                {{ user.status === 'active' ? '禁用' : '恢复' }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="mobile-records">
      <article v-for="user in data.items" :key="user.account" class="record-card">
        <div class="row between">
          <h3>{{ user.account }}</h3>
          <StatusBadge
            :status="user.status"
            :label="user.status === 'cancelled' ? '已注销' : undefined"
          />
        </div>
        <p class="small muted">
          {{ user.role === 'admin' ? '管理员' : '普通用户' }} ·
          {{ user.douyin_account_count }} 个抖音号 · 注册周期 {{ user.lifecycle_no }}
        </p>
        <p class="small muted">创建于 {{ dateTime(user.created_at, true) }}</p>
        <p class="small muted">套餐：{{ subscriptionSummaryText(user.subscription) }}</p>
        <p class="small muted">永久额度：{{ user.permanent_quota_remaining }} 条</p>
        <p v-if="user.disabled_reason" class="notice">{{ user.disabled_reason }}</p>
        <div class="row wrap">
          <RouterLink
            class="text-button"
            :to="{ path: '/admin/accounts', query: { owner_account: user.account } }"
          >
            抖音号
</RouterLink
          ><RouterLink
            class="text-button"
            :to="{
              path: '/admin/runs',
              query: {
                owner_account: user.account,
                scope: 'account',
                days: '0',
                account_return_to: route.fullPath,
              },
            }"
          >
            账号运行记录
</RouterLink
          ><button
            v-if="user.role !== 'admin' && user.status !== 'cancelled'"
            class="text-button danger"
            :disabled="!!busy"
            @click="change(user)"
          >
            {{ user.status === 'active' ? '禁用账号' : '恢复账号' }}
          </button>
        </div>
      </article>
    </div>
  </CollectionShell>
</template>
