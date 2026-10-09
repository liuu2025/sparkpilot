<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ChevronDown, Crown, MessageCircle } from 'lucide-vue-next'
import { ElMessage } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import PaginationBar from '@/shared/components/PaginationBar.vue'
import SupportGroupDialog from '@/modules/support/components/SupportGroupDialog.vue'
import { useResource } from '@/shared/composables/useResource'
import { subscriptionApi } from '../adapters/api'
import { useClaimableOffers } from '../application/claimableOffers'
import { dateTime, errorText } from '@/shared/lib/format'
import { invalidateResourceCache, loadFreshCachedResource } from '@/shared/lib/resourceCache'
import type { Entitlement } from '../domain/types'

type Section = 'redeem' | 'offers' | 'history' | 'help'
type HistoryState = '' | 'active' | 'scheduled' | 'expired' | 'terminated'

const desktop = window.matchMedia('(min-width:768px)').matches
const claimableOffers = useClaimableOffers()
const { data, error, loading, load } = useResource(
  async () => {
    const [status, offers] = await Promise.all([
      loadFreshCachedResource('subscription:status', subscriptionApi.status, 30_000),
      claimableOffers.refresh(),
    ])
    return { status, offers }
  },
  null,
  0,
  undefined,
  { key: 'subscription:overview', staleTime: 30_000 },
)
const historyPage = ref(1)
const historyState = ref<HistoryState>('')
const historySize = ref(desktop ? 20 : 10)
const historyRequested = ref(desktop)
const {
  data: historyData,
  error: historyError,
  loading: historyLoading,
  load: loadHistory,
} = useResource(
  () =>
    subscriptionApi.entitlements({
      limit: historySize.value,
      offset: (historyPage.value - 1) * historySize.value,
      ...(historyState.value ? { state: historyState.value } : {}),
    }),
  {
    entitlements: [],
    total: 0,
    counts: { all: 0, active: 0, scheduled: 0, expired: 0, terminated: 0 },
  },
  0,
  undefined,
  {
    key: () =>
      `subscription:history:${historyState.value || 'all'}:${historyPage.value}:${historySize.value}`,
    staleTime: 60_000,
    immediate: desktop,
  },
)
const busy = ref('')
const redemptionText = ref('')
const redeeming = ref(false)
const supportOpen = ref(false)
const activeSection = ref<Section | null>(null)

watch(
  () => data.value?.offers,
  (offers) => {
    if (offers) claimableOffers.sync(offers)
  },
)

const offerSummary = computed(() =>
  claimableOffers.count ? `${claimableOffers.count}个套餐可以领取` : '目前没有可领取套餐',
)
const historySummary = computed(() => {
  if (!historyRequested.value) return '展开查看全部套餐记录'
  const counts = historyData.value.counts
  return `生效中 ${counts.active} · 待生效 ${counts.scheduled} · 已结束 ${counts.expired + counts.terminated}`
})

function toggleSection(section: Section) {
  const opening = activeSection.value !== section
  activeSection.value = opening ? section : null
  if (opening && section === 'history' && !historyRequested.value) {
    historyRequested.value = true
    void loadHistory(false, false)
  }
}

async function reloadAll() {
  invalidateResourceCache('subscription:')
  claimableOffers.invalidate()
  await Promise.all([load(), historyRequested.value ? loadHistory() : Promise.resolve()])
}

async function claim(id: string) {
  busy.value = id
  try {
    await subscriptionApi.claim(id)
    ElMessage.success('套餐已领取')
    await reloadAll()
  } catch (e) {
    ElMessage.error(errorText(e))
  } finally {
    busy.value = ''
  }
}

async function redeem() {
  if (!redemptionText.value.trim()) {
    ElMessage.warning('请粘贴卡密或包含卡密的完整说明')
    return
  }
  redeeming.value = true
  try {
    const result = await subscriptionApi.redeem(redemptionText.value)
    ElMessage.success(
      result.already_redeemed ? '该卡密已由当前账号兑换，无需重复操作' : '卡密兑换成功',
    )
    redemptionText.value = ''
    await reloadAll()
  } catch (e) {
    ElMessage.error(errorText(e))
  } finally {
    redeeming.value = false
  }
}

async function setHistoryState(state: HistoryState) {
  historyState.value = state
  historyPage.value = 1
  await loadHistory()
}

async function setHistoryPage(page: number) {
  historyPage.value = page
  await loadHistory()
}

async function setHistorySize(size: number) {
  historySize.value = size
  historyPage.value = 1
  await loadHistory()
}

function sourceText(item: Entitlement) {
  if (item.source === 'admin_grant') return '管理员发放'
  if (item.source === 'redemption_code') return '卡密兑换'
  return '领取套餐'
}

const stateNames: Record<string, string> = {
  active: '生效中',
  scheduled: '待生效',
  expired: '已结束',
  terminated: '已终止',
}
</script>

<template>
  <div class="narrow-page stack subscription-page">
    <PageHeader
      title="我的套餐"
      back="/me"
      description="有效期内，每个抖音号独立使用每日发送额度。"
    />
    <StatePanel :loading="loading" :error="error" @retry="load()" />
    <template v-if="data && !loading && !error">
      <section class="panel stack subscription-summary">
        <div class="row">
          <span class="avatar"><Crown /></span>
          <div>
            <h2>
              {{
                data.status.unlimited
                  ? '管理员权益'
                  : data.status.active
                    ? '套餐使用中'
                    : '暂无有效套餐'
              }}
            </h2>
            <p class="small muted">
              {{ data.status.unlimited ? '发送目标数量不限' : '每个抖音号每天最多30个目标' }}
            </p>
          </div>
        </div>
        <p v-if="data.status.active_until" class="notice">
          有效至 {{ dateTime(data.status.active_until) }}
        </p>
      </section>

      <div class="subscription-section" :class="{ active: activeSection === 'redeem' }">
        <button type="button" class="subscription-section-trigger" :aria-expanded="activeSection === 'redeem'" @click="toggleSection('redeem')">
          <span><strong>兑换卡密</strong><small>粘贴卡密开通或续期</small></span><ChevronDown :size="19" />
        </button>
        <div class="subscription-section-content">
          <section class="panel stack">
            <div class="desktop-section-heading">
              <h2>兑换卡密</h2>
              <p class="small muted">可以粘贴纯卡密，也可以直接粘贴管理员发来的完整说明。</p>
            </div>
            <textarea v-model="redemptionText" maxlength="4096" placeholder="粘贴卡密或包含卡密的完整说明" aria-label="套餐卡密" />
            <button class="btn full" :disabled="redeeming" @click="redeem">{{ redeeming ? '正在兑换…' : '立即兑换' }}</button>
          </section>
        </div>
      </div>

      <div class="subscription-section" :class="{ active: activeSection === 'offers' }">
        <button type="button" class="subscription-section-trigger" :aria-expanded="activeSection === 'offers'" @click="toggleSection('offers')">
          <span><strong class="label-with-dot">可领取套餐<span v-if="claimableOffers.hasClaimable" class="attention-dot" aria-label="有可领取套餐" /></strong><small>{{ offerSummary }}</small></span><ChevronDown :size="19" />
        </button>
        <div class="subscription-section-content">
          <section class="panel stack">
            <h2 class="desktop-section-heading label-with-dot">可领取套餐<span v-if="claimableOffers.hasClaimable" class="attention-dot" aria-label="有可领取套餐" /></h2>
            <p v-if="!data.offers?.length" class="muted small">目前没有可领取的套餐。</p>
            <article v-for="offer in data.offers" :key="offer.id" class="record-card">
              <div class="row between"><h3 class="break">{{ offer.name }}</h3><span class="badge">{{ offer.validity_type === 'duration' ? offer.duration_days + '天' : '活动套餐' }}</span></div>
              <p class="small muted">{{ offer.validity_type === 'duration' ? '领取后生效，可叠加有效期' : '统一结束时间：' + dateTime(offer.fixed_expires_at) }}</p>
              <button class="btn secondary" :disabled="offer.claimed || !!busy" @click="claim(offer.id)">{{ offer.claimed ? '已领取' : busy === offer.id ? '领取中…' : '领取套餐' }}</button>
            </article>
          </section>
        </div>
      </div>

      <div class="subscription-section" :class="{ active: activeSection === 'history' }">
        <button type="button" class="subscription-section-trigger" :aria-expanded="activeSection === 'history'" @click="toggleSection('history')">
          <span><strong>套餐记录</strong><small>{{ historySummary }}</small></span><ChevronDown :size="19" />
        </button>
        <div class="subscription-section-content">
          <section class="panel history-panel">
            <h2 class="desktop-section-heading">套餐记录</h2>
            <div class="history-filters pills" aria-label="套餐记录状态">
              <button :class="{ active: historyState === '' }" @click="setHistoryState('')">全部 {{ historyData.counts.all }}</button>
              <button :class="{ active: historyState === 'active' }" @click="setHistoryState('active')">生效中 {{ historyData.counts.active }}</button>
              <button :class="{ active: historyState === 'scheduled' }" @click="setHistoryState('scheduled')">待生效 {{ historyData.counts.scheduled }}</button>
              <button :class="{ active: historyState === 'expired' }" @click="setHistoryState('expired')">已结束 {{ historyData.counts.expired }}</button>
              <button v-if="historyData.counts.terminated" :class="{ active: historyState === 'terminated' }" @click="setHistoryState('terminated')">已终止 {{ historyData.counts.terminated }}</button>
            </div>
            <StatePanel :loading="historyLoading" :error="historyError" :empty="!historyData.total" @retry="loadHistory()" />
            <div v-if="!historyLoading && !historyError" class="history-list">
              <article v-for="item in historyData.entitlements" :key="item.id" class="record-card stack">
                <div class="row between">
                  <strong>{{ sourceText(item) }}</strong>
                  <span class="badge" :class="{ good: item.state === 'active', warn: item.state === 'scheduled' }">{{ stateNames[item.state || ''] || '状态未知' }}</span>
                </div>
                <p class="small muted">
                  <template v-if="item.duration_days">{{ item.duration_days }}天 · </template>{{ dateTime(item.starts_at) }}<br>至 {{ dateTime(item.expires_at) }}
                  <template v-if="item.terminated_at"><br>终止于 {{ dateTime(item.terminated_at) }}</template>
                </p>
              </article>
            </div>
            <PaginationBar v-if="historyData.total > historySize" :page="historyPage" :size="historySize" :total="historyData.total" @change="setHistoryPage" @resize="setHistorySize" />
          </section>
        </div>
      </div>
    </template>

    <div class="subscription-section" :class="{ active: activeSection === 'help' }">
      <button type="button" class="subscription-section-trigger" :aria-expanded="activeSection === 'help'" @click="toggleSection('help')">
        <span><strong>套餐与使用帮助</strong><small>套餐、额度和使用问题</small></span><ChevronDown :size="19" />
      </button>
      <div class="subscription-section-content">
        <section class="panel stack">
          <div class="desktop-section-heading"><h2>套餐与使用帮助</h2><p class="small muted">套餐领取、发送额度或使用过程有疑问，可以加入Sparkpilot官方交流群。</p></div>
          <button type="button" class="btn secondary full" @click="supportOpen = true"><MessageCircle :size="18" />查看官方QQ群</button>
        </section>
      </div>
    </div>
    <SupportGroupDialog v-model="supportOpen" />
  </div>
</template>

<style scoped>
.subscription-section-trigger { display: none; }
.subscription-section-content > .panel { width: 100%; }
.desktop-section-heading p { margin-top: 6px; }
.history-panel { display: grid; gap: 16px; }
.history-filters { margin: 0; }
.history-list { display: grid; gap: 12px; }
.history-panel :deep(.pagination) { margin: 0; padding-inline: 0; }
@media (min-width: 768px) { .subscription-section { display: contents; } }
@media (max-width: 767px) {
  .subscription-page { gap: 12px; }
  .subscription-section { overflow: hidden; border: 1px solid var(--line); border-radius: 14px; background: var(--surface); }
  .subscription-section-trigger { width: 100%; min-height: 68px; padding: 14px 16px; display: flex; align-items: center; justify-content: space-between; gap: 14px; border: 0; color: var(--text); background: transparent; text-align: left; }
  .subscription-section-trigger span { min-width: 0; display: grid; gap: 4px; }
  .subscription-section-trigger strong { font-size: 15px; }
  .subscription-section-trigger small { overflow: hidden; color: var(--muted); font-size: 11px; font-weight: 400; text-overflow: ellipsis; white-space: nowrap; }
  .subscription-section-trigger > svg { flex: 0 0 auto; color: var(--muted); transition: transform 180ms ease; }
  .subscription-section-content { display: none; }
  .subscription-section.active .subscription-section-trigger { color: var(--primary); background: var(--primary-soft); }
  .subscription-section.active .subscription-section-trigger > svg { transform: rotate(180deg); }
  .subscription-section.active .subscription-section-content { display: block; border-top: 1px solid var(--line); }
  .subscription-section-content > .panel { padding: 16px; border: 0; border-radius: 0; background: transparent; }
  .desktop-section-heading { display: none; }
  .history-filters { display: flex; overflow-x: auto; flex-wrap: nowrap; padding-bottom: 2px; scrollbar-width: none; }
  .history-filters::-webkit-scrollbar { display: none; }
  .history-filters button { flex: 0 0 auto; }
}
</style>
