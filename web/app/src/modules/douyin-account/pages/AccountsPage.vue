<script setup lang="ts">
import { computed, watch } from 'vue'
import { Plus, ArrowUpRight, CalendarClock, ShieldCheck, Crown } from 'lucide-vue-next'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import { useResource } from '@/shared/composables/useResource'
import { accountApi } from '../adapters/api'
import type { Account, AccountPage } from '../domain/types'
import { get } from '@/shared/api/http'
import type { components } from '@/shared/api/schema'
import { dateTime } from '@/shared/lib/format'
import { automaticSendingText } from '../domain/credential'
import { settingsApi } from '@/modules/automation-settings/adapters/api'
import type { DailyUsage } from '@/modules/automation-settings/domain/usage'
import { metricText } from '@/modules/automation-settings/domain/usage'
import { subscriptionApi } from '@/modules/subscription/adapters/api'
import LoginMaintenanceHint from '../components/LoginMaintenanceHint.vue'

type ParticipationState = {
  text: string
  tone: 'good' | 'warning' | 'neutral'
  packageLink?: boolean
}

const { data, error, loading, load } = useResource(
  accountApi.list,
  { accounts: [], account_limit: 2, remaining_slots: 2 } as AccountPage,
  30000,
  undefined,
  { key: 'accounts:list', staleTime: 15_000 },
)
const {
  data: plans,
  error: plansError,
  loading: plansLoading,
} = useResource(
  () =>
    get<{ schedules: components['schemas']['SchedulePreview'][] }>('/automation/schedule-preview'),
  { schedules: [] },
  30000,
  undefined,
  { key: 'accounts:schedule-preview', staleTime: 30_000 },
)
const {
  data: subscription,
  error: subscriptionError,
  loading: subscriptionLoading,
} = useResource(subscriptionApi.status, null, 30000, undefined, {
  key: 'subscription:status',
  staleTime: 30_000,
})
const packageSummary = computed(() => {
  if (subscriptionLoading.value) return '正在读取套餐状态'
  if (subscriptionError.value || !subscription.value) return '套餐状态暂时无法读取'
  if (subscription.value.unlimited) return '管理员权益 · 发送目标不限'
  if (subscription.value.long_term_authorized) return '长期授权套餐使用中'
  if (subscription.value.active && subscription.value.active_until)
    return `套餐有效至 ${dateTime(subscription.value.active_until)}`
  const now = Date.now()
  const future = subscription.value.entitlements
    .filter((item) => new Date(item.starts_at).getTime() > now)
    .sort((a, b) => new Date(a.starts_at).getTime() - new Date(b.starts_at).getTime())[0]
  if (future) return `套餐将于 ${dateTime(future.starts_at)} 生效`
  return '当前暂无有效套餐'
})
const dailyQuotaSummary = computed(() => {
  if (subscriptionLoading.value) return '正在读取发送额度'
  if (subscriptionError.value || !subscription.value) return '发送额度暂时无法读取'
  if (subscription.value.unlimited) return '今日免费额度：不限'
  const quota = subscription.value.quota
  return `今日免费额度：已用 ${quota.daily_used} / ${quota.daily_limit} 条`
})
const permanentQuotaSummary = computed(() => {
  if (subscriptionLoading.value || subscriptionError.value || !subscription.value) return ''
  if (subscription.value.unlimited) return '永久额度：不限'
  return `永久额度：剩余 ${subscription.value.quota.permanent_remaining} 条`
})
const plan = (uid: string) => plans.value.schedules?.find((item) => item.douyin_uid === uid)
const next = (uid: string) =>
  plan(uid)?.next_occurrences?.[0]
const scheduledLimitReached = (uid: string) => {
  const metric = usages.value[uid]?.scheduled_runs
  return Boolean(metric && !metric.unlimited && (metric.remaining ?? 0) <= 0)
}
const packageCovers = (isoTime: string) => {
  if (subscription.value?.unlimited || subscription.value?.long_term_authorized) return true
  const plannedAt = new Date(isoTime).getTime()
  return Boolean(
    subscription.value?.entitlements.some(
      (item) =>
        new Date(item.starts_at).getTime() <= plannedAt &&
        new Date(item.expires_at).getTime() > plannedAt,
    ),
  )
}
const participation = (account: Account): ParticipationState => {
  const credential = account.credential.status
  if (credential === 'invalid') {
    return { text: '暂不参与发送：登录已失效', tone: 'warning' }
  }
  if (credential === 'mismatch') {
    return { text: '暂不参与发送：登录账号不匹配', tone: 'warning' }
  }
  if (credential === 'checking') {
    return { text: '暂不参与发送：正在检测登录状态', tone: 'neutral' }
  }
  if (!account.automatic_sending_enabled) {
    return { text: '暂不参与发送', tone: 'neutral' }
  }
  if (plansLoading.value) {
    return { text: '正在确认发送资格', tone: 'neutral' }
  }
  if (plansError.value) {
    return { text: '发送资格暂时无法确认', tone: 'neutral' }
  }
  const accountPlan = plan(account.identity.uid)
  if (!accountPlan?.schedule_times.length) {
    return { text: '暂不参与发送：请完善发送设置', tone: 'warning' }
  }
  if (!accountPlan.real_sending_enabled) {
    return { text: '暂不参与发送：系统发送暂不可用', tone: 'warning' }
  }
  if (subscriptionLoading.value) {
    return { text: '正在确认发送资格', tone: 'neutral' }
  }
  if (subscriptionError.value || !subscription.value) {
    return { text: '发送资格暂时无法确认', tone: 'neutral' }
  }
  const nextOccurrence = accountPlan.next_occurrences[0]
  if (!subscription.value.unlimited && nextOccurrence && !packageCovers(nextOccurrence)) {
    return subscription.value.active
      ? {
          text: '暂不参与发送：下次计划时无有效套餐',
          tone: 'warning',
          packageLink: true,
        }
      : { text: '暂不参与发送：暂无有效套餐', tone: 'warning', packageLink: true }
  }
  if (!subscription.value.unlimited && !subscription.value.active && !nextOccurrence) {
    return { text: '暂不参与发送：暂无有效套餐', tone: 'warning', packageLink: true }
  }
  return { text: '可参与定时发送', tone: 'good' }
}
const usagesResource = useResource(
  async () => {
    const entries = await Promise.all(
      data.value.accounts.map(async (account) => {
        try {
          return [account.identity.uid, await settingsApi.usage(account.identity.uid)] as const
        } catch {
          return [account.identity.uid, null] as const
        }
      }),
    )
    return Object.fromEntries(entries) as Record<string, DailyUsage | null>
  },
  {} as Record<string, DailyUsage | null>,
  30000,
  undefined,
  {
    key: () => `accounts:usages:${data.value.accounts.map((item) => item.identity.uid).join(',')}`,
    staleTime: 30_000,
    immediate: false,
  },
)
const { data: usages } = usagesResource

watch(
  () => data.value.accounts.map((item) => item.identity.uid).join(','),
  (uids) => {
    if (uids) void loadUsagesFromCache()
  },
  { immediate: true },
)

function loadUsagesFromCache() {
  return usagesResource.load(true, false)
}
</script>
<template>
  <PageHeader title="我的抖音号" description="为重要的联系，安排好每一次问候。"
    >
<RouterLink v-if="data.remaining_slots !== 0" class="btn" to="/accounts/add"
      >
<Plus :size="17" />添加抖音号
</RouterLink
    >
</PageHeader
  >
  <div class="dashboard-banner">
    <div class="row">
      <ShieldCheck :size="24" />
      <div>
        <strong>只向你在抖音置顶的会话发送</strong>
        <p>好友备注与群名以抖音官方显示为准，发送对象由你管理。</p>
      </div>
    </div>
  </div>
  <RouterLink to="/subscription" class="package-summary panel row between">
    <span class="row">
      <Crown :size="19" />
      <span><strong>套餐与额度</strong><small>{{ packageSummary }}</small><small>{{ dailyQuotaSummary }}</small><small v-if="permanentQuotaSummary">{{ permanentQuotaSummary }}</small><small class="quota-sharing-note">说明：本平台账号下的所有抖音号共享套餐与发送额度。</small></span>
    </span>
    <span class="text-button small">查看 →</span>
  </RouterLink>
  <div class="section-head">
    <h2>
      已绑定账号
      <span class="muted small"
        >{{ data.accounts.length
        }}{{ data.account_limit === null ? '' : ' / ' + data.account_limit }}</span
      >
    </h2>
    <RouterLink to="/queue" class="text-button small">查看任务队列 →</RouterLink>
  </div>
  <StatePanel
    :loading="loading"
    :error="error"
    :empty="!data.accounts.length"
    text="添加第一个抖音号，开始设置发送计划"
    @retry="load()"
  />
  <div v-if="!loading && !error" class="account-grid">
    <article
      v-for="account in data.accounts"
      :key="account.identity.uid"
      class="panel account-card"
    >
      <div class="row">
        <span class="avatar">{{ account.identity.nickname.slice(0, 1) }}</span>
        <div class="grow">
          <h3 class="account-name truncate-name">{{ account.identity.nickname }}</h3>
          <p class="small muted break">抖音号：{{ account.identity.douyin_id }}</p>
        </div>
      </div>
      <div class="row wrap">
        <StatusBadge :status="account.credential.status" /><span class="small muted">{{
          automaticSendingText(account.automatic_sending_enabled, account.credential.status)
        }}</span
        ><span
          class="participation-status small"
          :class="'is-' + participation(account).tone"
        >
          · {{ participation(account).text }}
          <RouterLink
            v-if="participation(account).packageLink"
            class="participation-link"
            to="/subscription"
          >
            查看 →
          </RouterLink>
        </span>
      </div>
      <div class="row small muted">
        <CalendarClock :size="16" />
        <span class="account-plan-copy">
          <strong v-if="scheduledLimitReached(account.identity.uid)" class="account-plan-limit">
            今日定时发送次数已用完
          </strong>
          <span>{{
            next(account.identity.uid)
              ? '下次计划：' + dateTime(next(account.identity.uid), true)
              : '暂时没有即将执行的计划'
          }}</span>
        </span>
      </div>
      <div v-if="usages[account.identity.uid]" class="account-usage small">
        <span>本抖音号今日已发送 {{ usages[account.identity.uid]?.douyin_targets_used ?? 0 }} 条</span>
        <span>定时发送 {{ metricText(usages[account.identity.uid]?.scheduled_runs) }}</span>
      </div>
      <LoginMaintenanceHint :maintenance="account.login_maintenance" :uid="account.identity.uid" :credential-status="account.credential.status" show-action />
      <div class="account-status">
        <RouterLink
          :to="{ path: '/runs', query: { douyin_uid: account.identity.uid } }"
          class="text-button"
          >
运行记录
</RouterLink
        ><RouterLink
          class="btn secondary"
          :to="'/accounts/' + encodeURIComponent(account.identity.uid)"
          >
管理设置<ArrowUpRight :size="16"
        />
</RouterLink>
      </div>
    </article>
  </div>
</template>

<style scoped>
.account-plan-copy {
  display: grid;
  gap: 0.25rem;
}

.quota-sharing-note {
  color: var(--muted);
}

.account-plan-limit {
  color: var(--warning-text);
  font-weight: 600;
}

.participation-status {
  min-width: 0;
  font-weight: 600;
}

.participation-status.is-good {
  color: var(--success-text);
}

.participation-status.is-warning {
  color: var(--warning-text);
}

.participation-status.is-neutral {
  color: var(--muted);
}

.participation-link {
  color: var(--primary);
  white-space: nowrap;
}

.package-summary {
  color: inherit;
  text-decoration: none;
  padding: 14px 18px;
}

.package-summary > .row {
  flex: 1;
  min-width: 0;
}

.package-summary > .row > span:last-child {
  min-width: 0;
}

.package-summary > .text-button {
  flex: 0 0 auto;
  white-space: nowrap;
}

.package-summary small {
  display: block;
  color: var(--muted);
  margin-top: 3px;
}
</style>
