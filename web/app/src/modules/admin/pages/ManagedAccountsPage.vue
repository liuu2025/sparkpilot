<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { adminApi } from '../adapters/api'
import { useCollection } from '../application/useCollection'
import type { ManagedAccount } from '../domain/types'
import CollectionShell from '../components/CollectionShell.vue'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import { errorText } from '@/shared/lib/format'
import { automaticSendingText } from '@/modules/douyin-account/domain/credential'
import { subscriptionSummaryText } from '@/modules/subscription/domain/summary'
const { data, error, loading, load, query } = useCollection(async (p) => {
  const result = await adminApi.accounts(p)
  return { items: result.accounts, total: result.total }
}, 'admin:accounts')
const router = useRouter()
const search = ref(query.field('query'))
const working = ref('')
async function checkCredential(account: ManagedAccount) {
  try {
    await ElMessageBox.confirm(
      `确认检测抖音号 ${account.identity.nickname}（${account.identity.douyin_id}）的登录凭证？`,
      '确认检测登录凭证',
      { confirmButtonText: '开始检测', cancelButtonText: '取消' },
    )
    working.value = `credential:${account.identity.uid}`
    await adminApi.checkCredential(account.identity.uid)
    ElMessage.success('登录凭证检测已开始')
    await load()
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorText(e))
  } finally {
    working.value = ''
  }
}
async function dryRun(account: ManagedAccount) {
  try {
    await ElMessageBox.confirm(
      '只读取当前发送目标（已选目标模式下为勾选的好友或群聊，未切换时为置顶会话），不输入或发送消息，也不占用发送额度。检查结果仅管理员可见。',
      '管理员只读检查',
      { confirmButtonText: '开始检查', cancelButtonText: '取消' },
    )
    working.value = `dry:${account.identity.uid}`
    const run = await adminApi.dryRun(account.identity.uid)
    await router.push('/admin/runs/' + run.id)
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorText(e))
  } finally {
    working.value = ''
  }
}
</script>
<template>
  <CollectionShell
    title="全部抖音号"
    description="协助用户修改设置，账号归属保持不变。"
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
      <form class="filter-bar" @submit.prevent="query.set({ query: search })">
        <input
          v-model="search"
          class="search-field"
          placeholder="抖音号、昵称或平台账号（支持片段）"
          aria-label="搜索抖音号、昵称或平台账号"
        ><button class="btn secondary">查询</button>
      </form>
    </template>
    <div class="desktop-table table-scroll">
      <table class="data-table">
        <thead>
          <tr>
            <th>抖音号</th>
            <th>归属账号</th>
            <th>发送状态</th>
            <th>套餐</th>
            <th>管理</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in data.items" :key="a.identity.uid">
            <td>
              <strong class="truncate-name">{{ a.identity.nickname }}</strong
              ><small>{{ a.identity.douyin_id }}</small>
            </td>
            <td>
              {{ a.owner_platform_account }}<small>注册周期 {{ a.owner_lifecycle_no }}</small>
            </td>
            <td>
              <StatusBadge :status="a.credential.status" /><small>{{
                automaticSendingText(a.automatic_sending_enabled, a.credential.status)
              }}</small
              ><small
                :class="a.participation.eligible ? 'eligibility-good' : 'eligibility-warning'"
                >{{ a.participation.message }}</small
              >
            </td>
            <td>
              <span class="small">{{ subscriptionSummaryText(a.subscription) }}</span>
            </td>
            <td>
              <RouterLink
                :to="'/admin/accounts/' + encodeURIComponent(a.identity.uid)"
                class="text-button"
              >
                管理设置
</RouterLink
              ><br><button class="text-button" :disabled="!!working" @click="checkCredential(a)">
                检测登录凭证
              </button>
              <br><button class="text-button" :disabled="!!working" @click="dryRun(a)">
                只读检查
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="mobile-records">
      <article v-for="a in data.items" :key="a.identity.uid" class="record-card">
        <div class="row between">
          <h3 class="grow break">{{ a.identity.nickname }}</h3>
          <StatusBadge :status="a.credential.status" />
        </div>
        <p class="small muted break">
          抖音号 {{ a.identity.douyin_id }}<br>归属平台账号 {{ a.owner_platform_account }} ·
          注册周期 {{ a.owner_lifecycle_no }}
        </p>
        <p class="small muted">
          {{ automaticSendingText(a.automatic_sending_enabled, a.credential.status) }}
        </p>
        <p
          class="small"
          :class="a.participation.eligible ? 'eligibility-good' : 'eligibility-warning'"
        >
          {{ a.participation.message }}
        </p>
        <p class="small muted">套餐：{{ subscriptionSummaryText(a.subscription) }}</p>
        <div class="row wrap">
          <RouterLink
            :to="'/admin/accounts/' + encodeURIComponent(a.identity.uid)"
            class="text-button"
          >
            管理设置 →
</RouterLink
          ><button class="text-button" :disabled="!!working" @click="checkCredential(a)">
            检测登录凭证
          </button>
          <button class="text-button" :disabled="!!working" @click="dryRun(a)">只读检查</button>
        </div>
      </article>
    </div>
  </CollectionShell>
</template>

<style scoped>
.eligibility-good {
  color: var(--success-text);
}

.eligibility-warning {
  color: var(--warning-text);
}
</style>
