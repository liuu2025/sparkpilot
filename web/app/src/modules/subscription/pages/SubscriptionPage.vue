<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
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
import type { Entitlement, QuotaLedgerEntry } from '../domain/types'
import HubRedemptionStatus from '../components/HubRedemptionStatus.vue'
import PlanTierTable from '../components/PlanTierTable.vue'
import type { HubRedemption } from '../domain/types'

type Section = 'quota' | 'redeem' | 'offers' | 'history' | 'help'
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

const tierExpiries = computed<Record<string, string>>(() => {
  const status = data.value?.status
  if (!status || status.unlimited) return {}
  const nowMs = Date.now()
  const byTier: Record<string, Array<{ start: number; end: number }>> = {}
  for (const item of status.entitlements || []) {
    const code = item.tier_code || 'member'
    const start = Date.parse(item.starts_at)
    const end = Date.parse(item.expires_at)
    if (!Number.isFinite(start) || !Number.isFinite(end) || end <= nowMs) continue
    ;(byTier[code] ||= []).push({ start, end })
  }
  const out: Record<string, string> = {}
  for (const [code, ranges] of Object.entries(byTier)) {
    ranges.sort((a, b) => a.start - b.start)
    let coverageEnd = nowMs
    for (const r of ranges) {
      if (r.start <= coverageEnd && r.end > coverageEnd) coverageEnd = r.end
    }
    if (coverageEnd > nowMs) out[code] = new Date(coverageEnd).toISOString()
  }
  return out
})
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
const redemptionSource = ref<'local' | 'hub'>('local')
let hubDefaultApplied = false
const hubEnabled = ref(false), hubRecords = ref<HubRedemption[]>([]), hubError = ref('')
let hubTimer: ReturnType<typeof setTimeout> | undefined
let disposed = false
async function loadHubRecords() {
  clearTimeout(hubTimer)
  try {
    const result = await subscriptionApi.hubRedemptions()
    if (disposed) return
    const previous = new Set(hubRecords.value.filter((r) => r.state !== 'credited').map((r) => r.id))
    hubEnabled.value = result.enabled
    if (result.enabled && !hubDefaultApplied) {
      redemptionSource.value = 'hub'
      hubDefaultApplied = true
    } else if (!result.enabled) {
      redemptionSource.value = 'local'
    }
    hubRecords.value = result.records
    hubError.value = ''
    if (result.records.some((r) => r.state === 'credited' && previous.has(r.id))) {
      quotaLoaded.value = false
      await reloadAll()
    }
    if (result.records.some((r) => ['prepared', 'submitting', 'confirmed'].includes(r.state))) {
      hubTimer = setTimeout(loadHubRecords, 5000)
    }
  } catch (e) {
    if (!disposed) { hubError.value = errorText(e); hubTimer = setTimeout(loadHubRecords, 10000) }
  }
}
onMounted(loadHubRecords)
onBeforeUnmount(() => { disposed = true; clearTimeout(hubTimer) })
const redeeming = ref(false)
const supportOpen = ref(false)
const activeSection = ref<Section | null>(null)
const quotaEntries=ref<QuotaLedgerEntry[]>([]), quotaTotal=ref(0), quotaLoading=ref(false), quotaLoaded=ref(false)
async function loadQuotaLedger(){quotaLoading.value=true;try{const r=await subscriptionApi.quotaLedger({limit:20,offset:0});quotaEntries.value=r.entries;quotaTotal.value=r.total;quotaLoaded.value=true}catch(e){ElMessage.error(errorText(e))}finally{quotaLoading.value=false}}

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
  if (opening && section === 'quota' && !quotaLoaded.value) void loadQuotaLedger()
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
  if (redemptionSource.value === 'hub') {
    if (!redemptionText.value.trim()) { ElMessage.warning('请输入中枢提供的完整卡密'); return }
    redeeming.value = true
    try {
      const result = await subscriptionApi.redeemHub(redemptionText.value.trim())
      if (result.state === 'credited') {
        ElMessage.success('中枢卡密权益已到账')
        redemptionText.value = ''
        quotaLoaded.value = false
        await reloadAll()
      } else if (result.state !== 'rejected') {
        redemptionText.value = ''
        ElMessage.info('兑换正在处理，到账状态会自动更新')
      }
      await loadHubRecords()
    } catch (e) {
      ElMessage.error(errorText(e))
      await loadHubRecords()
    } finally { redeeming.value = false }
    return
  }
  const codes = extractCardCodes(redemptionText.value)
  if (!redemptionText.value.trim() || !codes.length) {
    ElMessage.warning('请粘贴卡密或包含卡密的完整说明')
    return
  }
  if (codes.length > 1) {
    ElMessage.warning('一次只能兑换一张卡密，请保留一张后重试')
    return
  }
  redeeming.value = true
  try {
    if (codes[0].startsWith('SPQ-')) {
      const result = await subscriptionApi.redeemQuota(redemptionText.value)
      ElMessage.success(
        result.already_redeemed
          ? '该额度卡密已由当前账号兑换，无需重复操作'
          : `兑换成功，已增加 ${result.amount} 条永久额度`,
      )
      quotaLoaded.value = false
    } else {
      const result = await subscriptionApi.redeem(redemptionText.value)
      ElMessage.success(
        result.already_redeemed ? '该套餐卡密已由当前账号兑换，无需重复操作' : '套餐卡密兑换成功',
      )
    }
    redemptionText.value = ''
    await reloadAll()
  } catch (e) {
    ElMessage.error(errorText(e))
  } finally {
    redeeming.value = false
  }
}

function extractCardCodes(text: string) {
  const normalized = text.replace(/[‐‑‒–—―−－]/g, '-')
  const pattern = /SP[QK]\s*-\s*[A-HJ-KM-NP-Z2-9]{4}\s*-\s*[A-HJ-KM-NP-Z2-9]{4}\s*-\s*[A-HJ-KM-NP-Z2-9]{4}\s*-\s*[A-HJ-KM-NP-Z2-9]{4}/gi
  return [...new Set(normalized.match(pattern)?.map((code) => code.replace(/\s/g, '').toUpperCase()) || [])]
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
function tierNameOf(code?: string) {
  if (!code) return ''
  const matched = data.value?.status.tiers?.find((t) => t.tier_code === code)
  return matched?.display_name || (code === 'free' ? '免费版' : code)
}
</script>

<template>
  <div class="narrow-page stack subscription-page">
    <PageHeader
      title="我的套餐"
      back="/me"
      description="有效套餐或长期授权生效时，账号内所有抖音号共享每日免费额度和永久额度。"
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
                  : data.status.tier_name ||
                    (data.status.tier_code === 'svip'
                      ? '超级会员'
                      : data.status.tier_code === 'member'
                        ? '会员'
                        : '免费版')
              }}
            </h2>
            <p class="small muted">
              {{
                data.status.unlimited
                  ? '发送目标数量不限'
                  : data.status.long_term_authorized
                    ? '长期授权使用中'
                    : data.status.tier_code === 'free'
                      ? data.status.quota.daily_limit > 0
                        ? `无需套餐，每日免费 ${data.status.quota.daily_limit} 条`
                        : '当前免费额度已关闭，请开通会员或兑换永久额度'
                      : '当前已解锁更多每日条数、绑定槽位和优先调度'
              }}
            </p>
          </div>
        </div>
        <PlanTierTable
          v-if="data.status.tiers?.length"
          :tiers="data.status.tiers"
          :current-tier-code="data.status.tier_code || ''"
          :tier-expiries="tierExpiries"
          :long-term-authorized="data.status.long_term_authorized"
          :unlimited="data.status.unlimited"
        />
      </section>

      <div v-if="!data.status.unlimited" class="subscription-section" :class="{ active: activeSection === 'quota' }">
        <button type="button" class="subscription-section-trigger" :aria-expanded="activeSection === 'quota'" @click="toggleSection('quota')"><span><strong>发送额度</strong><small>今日已用 {{ data.status.quota.daily_used }}/{{ data.status.quota.daily_limit }} · 永久剩余 {{ data.status.quota.permanent_remaining }}</small></span><ChevronDown :size="19" /></button>
        <div class="subscription-section-content"><section class="panel stack"><div class="desktop-section-heading"><h2>发送额度</h2><p class="small muted">平台账号内所有抖音号共享；每天先扣当日套餐额度，再扣永久额度。</p></div><div class="quota-grid"><div><span>今日可用额度</span><strong>{{ data.status.quota.daily_limit }}条</strong></div><div><span>今日已使用</span><strong>{{ data.status.quota.daily_used }}条</strong></div><div><span>今日剩余</span><strong>{{ data.status.quota.daily_remaining }}条</strong></div><div><span>永久额度剩余</span><strong>{{ data.status.quota.permanent_remaining }}条</strong></div></div><p class="small muted">任务结束后，明确未发送和未执行的额度会返还，结果未知暂不返还。</p><h3>永久额度记录</h3><p v-if="quotaLoading" class="muted small">正在读取…</p><p v-else-if="!quotaEntries.length" class="muted small">暂时没有永久额度增减记录。</p><article v-for="item in quotaEntries" :key="item.id" class="record-card"><div class="row between"><strong>{{ item.change_type==='run_reservation'?(item.delta>0?'发送任务返还':'发送任务预扣'):item.change_type==='code_redemption'?'额度卡密兑换':'管理员增加额度' }}</strong><span :class="item.delta>0?'good':'warn'">{{ item.delta>0?'+':'' }}{{ item.delta }}条</span></div><p class="small muted">余额 {{ item.balance_before }} → {{ item.balance_after }} · {{ dateTime(item.created_at) }}<template v-if="item.run_id"><br><router-link class="text-button" :to="`/runs/${item.run_id}`">查看关联运行</router-link></template><template v-if="item.note"><br>{{ item.note }}</template></p></article><p v-if="quotaTotal>quotaEntries.length" class="small muted">当前显示最近 {{ quotaEntries.length }} 条，共 {{ quotaTotal }} 条。</p></section></div>
      </div>

      <div class="subscription-section" :class="{ active: activeSection === 'redeem' }">
        <button type="button" class="subscription-section-trigger" :aria-expanded="activeSection === 'redeem'" @click="toggleSection('redeem')">
          <span><strong>兑换卡密</strong><small>支持套餐卡密和额度卡密</small></span><ChevronDown :size="19" />
        </button>
        <div class="subscription-section-content">
          <section class="panel stack">
            <div class="desktop-section-heading">
              <h2>兑换卡密</h2>
              <p class="small muted">{{ redemptionSource === 'local' ? '本项目套餐卡密和额度卡密支持纯卡密或管理员发来的完整说明。' : '中枢卡密在这里核销，权益到账后可在套餐或额度记录中查看。' }}</p>
            </div>
            <label v-if="hubEnabled" class="field">卡密来源
              <select v-model="redemptionSource" :disabled="redeeming">
                <option value="hub">中枢卡密</option>
                <option value="local">本项目卡密</option>
              </select>
            </label>
            <p v-if="redemptionSource === 'hub'" class="small muted">支持粘贴完整卡密，或包含卡密的祝福语、说明。无法识别时，请只粘贴卡密。套餐增加使用天数，额度卡增加永久发送额度。</p>
            <textarea v-model="redemptionText" maxlength="4096" :placeholder="redemptionSource === 'hub' ? '粘贴完整卡密，或包含卡密的祝福语、说明' : '粘贴卡密或包含卡密的完整说明'" aria-label="兑换卡密" />
            <button class="btn full" :disabled="redeeming" @click="redeem">{{ redeeming ? '正在兑换…' : '立即兑换' }}</button>
            <p v-if="hubError" class="notice error">{{ hubError }}</p>
            <template v-if="hubRecords.length">
              <h3>中枢兑换记录</h3>
              <HubRedemptionStatus v-for="record in hubRecords" :key="record.id" :record="record" />
            </template>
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
                  <strong>{{ sourceText(item) }}<span v-if="item.tier_code" class="small muted"> · {{ tierNameOf(item.tier_code) }}</span></strong>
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
          <div class="desktop-section-heading"><h2>套餐与使用帮助</h2><p class="small muted">套餐领取、发送额度或使用过程有疑问，可以查看官方联系方式。</p></div>
          <button type="button" class="btn secondary full" @click="supportOpen = true"><MessageCircle :size="18" />查看官方联系方式</button>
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
.quota-grid { display: grid; grid-template-columns: repeat(4,minmax(0,1fr)); gap: 10px; }
.quota-grid>div { display:grid; gap:6px; padding:13px; border:1px solid var(--line); border-radius:11px; background:var(--surface-soft); }
.quota-grid span { color:var(--muted); font-size:12px; }.quota-grid strong { font-size:19px; }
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
  .quota-grid { grid-template-columns:repeat(2,minmax(0,1fr)); }
}
</style>
