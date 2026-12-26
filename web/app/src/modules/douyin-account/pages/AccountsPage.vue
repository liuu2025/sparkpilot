<script setup lang="ts">
import { computed, watch } from 'vue'
import { Plus, ArrowUpRight, CalendarClock, Crown } from 'lucide-vue-next'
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
const tierBadgeLabel = computed(() => {
  if (!subscription.value) return ''
  if (subscription.value.unlimited) return '管理员'
  if (subscription.value.tier_name) return subscription.value.tier_name
  if (subscription.value.tier_code === 'svip') return '超级会员'
  if (subscription.value.tier_code === 'member') return '会员'
  return '免费版'
})
const dailyPlanMeta = computed(() => {
  if (subscriptionLoading.value) return '读取中'
  if (subscriptionError.value || !subscription.value) return '套餐信息暂不可用'
  if (subscription.value.unlimited) return '管理员账号'
  if (subscription.value.long_term_authorized) return `${tierBadgeLabel.value} · 长期授权`
  if (subscription.value.tier_code === 'free') {
    return subscription.value.quota.daily_limit > 0 ? '免费版 · 每日刷新' : '免费额度已关闭'
  }
  if (subscription.value.active && subscription.value.active_until)
    return `${tierBadgeLabel.value} ${dateTime(subscription.value.active_until, true)} 到期`
  const now = Date.now()
  const future = subscription.value.entitlements
    .filter((item) => new Date(item.starts_at).getTime() > now)
    .sort((a, b) => new Date(a.starts_at).getTime() - new Date(b.starts_at).getTime())[0]
  if (future) return `套餐 ${dateTime(future.starts_at, true)} 生效`
  return '免费版 · 每日刷新'
})
const dailyPlanWarning = computed(
  () =>
    !subscriptionLoading.value &&
    !subscriptionError.value &&
    !!subscription.value &&
    !subscription.value.unlimited &&
    !subscription.value.long_term_authorized &&
    subscription.value.tier_code === 'free' &&
    subscription.value.quota.daily_limit <= 0,
)
const permanentMeta = computed(() => {
  if (subscriptionLoading.value) return '读取中'
  if (subscriptionError.value || !subscription.value) return '—'
  if (subscription.value.unlimited) return '管理员账号'
  return '长期有效 · 不过期'
})
const dailyRemainingText = computed(() => {
  if (subscriptionLoading.value) return '—'
  if (subscriptionError.value || !subscription.value) return '—'
  if (subscription.value.unlimited) return '不限'
  return String(subscription.value.quota.daily_remaining)
})
const dailyLimitSuffix = computed(() => {
  if (!subscription.value || subscription.value.unlimited) return ''
  return ` / ${subscription.value.quota.daily_limit}`
})
const permanentRemainingText = computed(() => {
  if (subscriptionLoading.value || subscriptionError.value || !subscription.value) return '—'
  if (subscription.value.unlimited) return '不限'
  return String(subscription.value.quota.permanent_remaining)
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
    const freeActive =
      subscription.value.tier_code === 'free' && subscription.value.quota.daily_limit > 0
    if (!freeActive) {
      return subscription.value.active
        ? {
            text: '暂不参与发送：下次计划时无有效套餐',
            tone: 'warning',
            packageLink: true,
          }
        : { text: '暂不参与发送：暂无有效套餐', tone: 'warning', packageLink: true }
    }
  }
  if (
    !subscription.value.unlimited &&
    !subscription.value.active &&
    !nextOccurrence &&
    !(subscription.value.tier_code === 'free' && subscription.value.quota.daily_limit > 0)
  ) {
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
  <PageHeader title="我的抖音号" description="管理发送对象与每日定时问候"
    >
<RouterLink v-if="data.remaining_slots !== 0" class="btn" to="/accounts/add"
      >
<Plus :size="17" />添加抖音号
</RouterLink
    >
</PageHeader
  >
  <RouterLink to="/subscription" class="package-summary panel stack">
    <div class="row between">
      <span class="row summary-title">
        <Crown :size="18" />
        <strong>共享发送额度</strong>
        <span v-if="tierBadgeLabel" class="tier-chip">{{ tierBadgeLabel }}</span>
      </span>
      <span class="quota-link">套餐详情 →</span>
    </div>
    <div class="quota-grid">
      <div class="quota-cell">
        <div class="quota-value">{{ dailyRemainingText }}<small v-if="dailyLimitSuffix">{{ dailyLimitSuffix }}</small></div>
        <span class="quota-label">今日免费剩余</span>
        <span class="quota-meta" :class="{ warn: dailyPlanWarning }">{{ dailyPlanMeta }}</span>
      </div>
      <div class="quota-cell">
        <div class="quota-value">{{ permanentRemainingText }}</div>
        <span class="quota-label">永久额度剩余</span>
        <span class="quota-meta">{{ permanentMeta }}</span>
      </div>
    </div>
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
  padding: 14px 16px;
  gap: 12px;
}

.summary-title {
  gap: 7px;
  color: var(--text-secondary);
  font-size: 13px;
}

.tier-chip {
  padding: 2px 7px;
  border-radius: 6px;
  font-size: 11px;
  font-weight: 600;
  color: var(--primary);
  background: var(--primary-soft);
  border: 1px solid var(--primary-border);
}

.quota-link {
  font-size: 12px;
  font-weight: 500;
  color: var(--primary);
  white-space: nowrap;
}

.quota-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.quota-cell {
  min-width: 0;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--surface-soft);
  border: 1px solid var(--line-soft);
}

.quota-value {
  font-size: 20px;
  font-weight: 600;
  color: var(--text);
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
}

.quota-value small {
  font-size: 12px;
  font-weight: 400;
  color: var(--muted);
}

.quota-label {
  display: block;
  margin-top: 3px;
  font-size: 12px;
  font-weight: 500;
  color: var(--text-secondary);
}

.quota-meta {
  display: block;
  margin-top: 4px;
  font-size: 11px;
  line-height: 1.35;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.quota-meta.warn {
  color: var(--warning-text);
  font-weight: 500;
}

.account-card {
  gap: 12px;
}

.account-status {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.account-status .text-button,
.account-status .btn {
  min-height: 44px;
  justify-content: center;
  border-radius: 10px;
}

.account-status .text-button {
  display: inline-flex;
  align-items: center;
  border: 1px solid var(--line);
  background: var(--surface-soft);
  color: var(--text);
  font-weight: 500;
  text-decoration: none;
}
</style>
