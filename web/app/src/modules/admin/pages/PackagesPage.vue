<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import DateTimeField from '@/shared/components/DateTimeField.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import PaginationBar from '@/shared/components/PaginationBar.vue'
import { dateTime, errorText } from '@/shared/lib/format'
import {
  cachedResource,
  invalidateResourceCache,
  loadCachedResource,
  loadFreshCachedResource,
} from '@/shared/lib/resourceCache'
import { adminApi } from '../adapters/api'
import type { AdminEntitlement, AdminPackageOffer, PackageInput } from '../domain/types'

const route = useRoute()
const router = useRouter()
type Section = 'create' | 'offers' | 'records'
const requestedSection = String(route.query.view || '')
const section = ref<Section>(
  requestedSection === 'offers' || requestedSection === 'records' ? requestedSection : 'create',
)
const mode = ref<'grant' | 'offer'>('grant')
const grantScope = ref<'account' | 'all'>('account')
const bulkEstimate = ref<number | null>(null)
const createRequestID = () =>
  globalThis.crypto?.randomUUID?.() ||
  `bulk-${Date.now()}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}`
const bulkRequestID = ref(createRequestID())
const busy = ref(false)
const error = ref('')
const selectedAccount = String(route.query.target_account || '')
const lockedTarget = computed(() => !!selectedAccount && mode.value === 'grant')
const form = reactive({
  tier_code: 'member',
  target_account: selectedAccount,
  validity_type: 'duration' as 'duration' | 'fixed_date',
  duration_days: 30,
  fixed_expires_at: '',
  name: '',
  claim_start_at: '',
  claim_end_at: '',
})
const local = (value: string) => new Date(value + ':00+08:00').toISOString()
async function selectGrantScope(scope: 'account'|'all') {
  grantScope.value = scope
  if (scope === 'all' && bulkEstimate.value === null) bulkEstimate.value = (await adminApi.bulkGrantEstimate()).recipient_count
}

const offerFilters = reactive({ query: '', status: '', target_account: '' })
const offerPage = ref(1)
const offerSize = ref(window.matchMedia('(min-width:768px)').matches ? 20 : 10)
const offers = ref<AdminPackageOffer[]>([])
const offerTotal = ref(0)
const offersLoading = ref(false)
const offersError = ref('')

const recordFilters = reactive({ query: '', source: '', state: '' })
const recordPage = ref(1)
const recordSize = ref(window.matchMedia('(min-width:768px)').matches ? 20 : 10)
const records = ref<AdminEntitlement[]>([])
const recordTotal = ref(0)
const recordsLoading = ref(false)
const recordsError = ref('')

const offerStates: Record<string, string> = {
  scheduled: '未开始',
  claiming: '领取中',
  ended: '已结束',
  withdrawn: '已撤回',
}
const paidTiers = ref<Array<{ tier_code: string; display_name: string }>>([
  { tier_code: 'member', display_name: '会员' },
])
async function loadPaidTiers() {
  try {
    const res = await adminApi.planTiers()
    const list = res.tiers.filter((t) => !t.is_default && t.enabled)
    if (list.length) {
      paidTiers.value = list
      if (!list.some((t) => t.tier_code === form.tier_code)) {
        form.tier_code = list[0].tier_code
      }
    }
  } catch {
    // keep fallback
  }
}
onMounted(loadPaidTiers)
const entitlementStates: Record<string, string> = {
  active: '生效中',
  scheduled: '待生效',
  expired: '已过期',
  terminated: '已终止',
}
const sourceNames: Record<string, string> = {
  admin_grant: '直接发放',
  offer_claim: '活动领取',
  redemption_code: '卡密兑换',
}

async function submit() {
  error.value = ''
  try {
    if (form.validity_type === 'fixed_date' && !form.fixed_expires_at)
      throw new Error('请选择统一到期时间')
    if (mode.value === 'offer' && (!form.claim_start_at || !form.claim_end_at))
      throw new Error('请选择领取开始时间和截止时间')
    const input: PackageInput = {
      ...(mode.value==='grant'&&grantScope.value==='all'?{request_id:bulkRequestID.value}:{}),
      tier_code: form.tier_code,
      target_account: form.target_account.trim(),
      validity_type: form.validity_type,
      ...(form.validity_type === 'duration'
        ? { duration_days: form.duration_days }
        : { fixed_expires_at: local(form.fixed_expires_at) }),
    }
    if (mode.value === 'offer') {
      input.name = form.name.trim()
      input.claim_start_at = local(form.claim_start_at)
      input.claim_end_at = local(form.claim_end_at)
    }
    if (mode.value === 'grant' && grantScope.value === 'account' && !form.target_account.trim()) throw new Error('请输入目标平台账号')
    await ElMessageBox.confirm(
      mode.value === 'grant'
        ? grantScope.value === 'all' ? `确认给当前 ${bulkEstimate.value ?? 0} 个正常普通平台账号直接发放套餐？新注册用户不会获得本次套餐。` : `确认给平台账号 ${form.target_account} 发放套餐？`
        : '确认创建此套餐领取活动？',
      '确认套餐配置',
      { confirmButtonText: '确认', cancelButtonText: '取消' },
    )
    busy.value = true
    if (mode.value === 'grant') {
      let grantedCount: number | null = null
      if (grantScope.value === 'all') { const result=await adminApi.bulkGrant(input); grantedCount=result.success_count; bulkRequestID.value=createRequestID() }
      else await adminApi.grant(input)
      invalidateResourceCache('admin:package-records:')
      ElMessage.success(grantScope.value === 'all' ? `套餐已发放给 ${grantedCount ?? 0} 个账号` : '套餐已发放')
      await showSection('records')
    } else {
      await adminApi.offer(input)
      invalidateResourceCache('admin:package-offers:')
      ElMessage.success('领取活动已创建')
      await showSection('offers')
    }
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

async function loadOffers(force = true) {
  const params = {
    ...offerFilters,
    limit: offerSize.value,
    offset: (offerPage.value - 1) * offerSize.value,
  }
  const cacheKey = `admin:package-offers:${JSON.stringify(params)}`
  const cached = cachedResource<{ offers: AdminPackageOffer[]; total: number }>(cacheKey)
  if (cached) {
    offers.value = cached.data.offers
    offerTotal.value = cached.data.total
  }
  offersLoading.value = !cached
  offersError.value = ''
  try {
    const loader = () => adminApi.packageOffers(params)
    const result = force
      ? await loadCachedResource(cacheKey, loader, 10 * 60 * 1000)
      : await loadFreshCachedResource(cacheKey, loader, 30_000)
    offers.value = result.offers
    offerTotal.value = result.total
    if (result.total && (offerPage.value - 1) * offerSize.value >= result.total) {
      offerPage.value = Math.ceil(result.total / offerSize.value)
      await loadOffers(false)
    }
  } catch (e) {
    offersError.value = errorText(e)
  } finally {
    offersLoading.value = false
  }
}

async function loadRecords(force = true) {
  const params = {
    ...recordFilters,
    limit: recordSize.value,
    offset: (recordPage.value - 1) * recordSize.value,
  }
  const cacheKey = `admin:package-records:${JSON.stringify(params)}`
  const cached = cachedResource<{ entitlements: AdminEntitlement[]; total: number }>(cacheKey)
  if (cached) {
    records.value = cached.data.entitlements
    recordTotal.value = cached.data.total
  }
  recordsLoading.value = !cached
  recordsError.value = ''
  try {
    const loader = () => adminApi.packageEntitlements(params)
    const result = force
      ? await loadCachedResource(cacheKey, loader, 10 * 60 * 1000)
      : await loadFreshCachedResource(cacheKey, loader, 30_000)
    records.value = result.entitlements
    recordTotal.value = result.total
    if (result.total && (recordPage.value - 1) * recordSize.value >= result.total) {
      recordPage.value = Math.ceil(result.total / recordSize.value)
      await loadRecords(false)
    }
  } catch (e) {
    recordsError.value = errorText(e)
  } finally {
    recordsLoading.value = false
  }
}

async function showSection(value: Section) {
  section.value = value
  await router.replace({
    query: { ...route.query, view: value === 'create' ? undefined : value },
  })
  if (value === 'offers') await loadOffers(false)
  if (value === 'records') await loadRecords(false)
}
function searchOffers() {
  offerPage.value = 1
  void loadOffers()
}
function searchRecords() {
  recordPage.value = 1
  void loadRecords()
}
function validityText(item: { validity_type: string; duration_days?: number; fixed_expires_at?: string; expires_at?: string }) {
  return item.validity_type === 'duration'
    ? `${item.duration_days}天`
    : `有效至 ${dateTime(item.fixed_expires_at || item.expires_at, true)}`
}

onMounted(() => {
  if (section.value !== 'create') void showSection(section.value)
})
</script>

<template>
  <div class="content-page stack">
    <PageHeader title="套餐管理" back="/admin" description="发放套餐、管理领取活动并查询已发套餐。" />
    <div class="pills package-tabs" role="tablist" aria-label="套餐管理内容">
      <button :class="{ active: section === 'create' }" @click="showSection('create')">发放套餐</button>
      <button :class="{ active: section === 'offers' }" @click="showSection('offers')">活动管理</button>
      <button :class="{ active: section === 'records' }" @click="showSection('records')">套餐查询</button>
    </div>

    <template v-if="section === 'create'">
      <form class="panel form package-form" @submit.prevent="submit">
        <fieldset class="delivery-methods">
          <legend>发放方式</legend>
          <div class="delivery-options">
            <button type="button" :class="{ active: mode === 'grant' }" :aria-pressed="mode === 'grant'" @click="mode = 'grant'">
              <span class="selection-dot" aria-hidden="true" />
              <span><strong>直接发放</strong><small>指定账号生效</small></span>
            </button>
            <button type="button" :class="{ active: mode === 'offer' }" :aria-pressed="mode === 'offer'" @click="mode = 'offer'">
              <span class="selection-dot" aria-hidden="true" />
              <span><strong>创建领取活动</strong><small>用户自行领取</small></span>
            </button>
          </div>
        </fieldset>
        <p v-if="lockedTarget" class="notice">目标平台账号：{{ selectedAccount }}</p>
        <fieldset v-if="mode === 'grant'" class="delivery-methods"><legend>发放范围</legend><div class="delivery-options"><button type="button" :class="{active:grantScope==='account'}" @click="selectGrantScope('account')"><span class="selection-dot" /><span><strong>指定平台账号</strong><small>只发给一个账号</small></span></button><button type="button" :class="{active:grantScope==='all'}" @click="selectGrantScope('all')"><span class="selection-dot" /><span><strong>全部现有普通用户</strong><small>{{ bulkEstimate===null?'点击后统计人数':`当前预计 ${bulkEstimate} 人` }}</small></span></button></div><p v-if="grantScope==='all'" class="notice">按确认时的正常普通账号生成快照；管理员、已禁用、已注销和以后注册的账号不包含在内。</p></fieldset>
        <label v-if="mode === 'offer'" class="field">活动名称<input v-model="form.name" required maxlength="100" placeholder="例如 月度体验活动"></label>
        <label v-if="mode==='offer'||grantScope==='account'" class="field">目标平台账号<input v-model="form.target_account" inputmode="numeric" :readonly="lockedTarget" :required="mode === 'grant'" :placeholder="mode === 'offer' ? '留空表示所有账号都可领取' : '请输入平台账号'"></label>
        <label class="field">套餐档位<select v-model="form.tier_code"><option v-for="tier in paidTiers" :key="tier.tier_code" :value="tier.tier_code">{{ tier.display_name }}</option></select></label>
        <label class="field">有效期类型<select v-model="form.validity_type"><option value="duration">天数型 · 可以叠加</option><option value="fixed_date">固定结束日期</option></select></label>
        <label v-if="form.validity_type === 'duration'" class="field">时长<select v-model="form.duration_days"><option :value="7">周卡 · 7天</option><option :value="30">月卡 · 30天</option><option :value="90">季卡 · 90天</option></select></label>
        <DateTimeField v-else v-model="form.fixed_expires_at" label="统一到期时间（北京时间）" required />
        <template v-if="mode === 'offer'">
          <DateTimeField v-model="form.claim_start_at" label="领取开始时间（北京时间）" required />
          <DateTimeField v-model="form.claim_end_at" label="领取截止时间（北京时间）" :min="form.claim_start_at" required />
        </template>
        <p v-if="error" class="notice error" role="alert">{{ error }}</p>
        <button class="btn full" :disabled="busy">{{ busy ? '正在提交…' : mode === 'grant' ? '发放套餐' : '创建活动' }}</button>
      </form>
    </template>

    <section v-else-if="section === 'offers'" class="panel records-panel">
      <div class="records-top">
        <div class="section-head"><div><h2>活动管理</h2><p class="muted small">管理用户可以领取的套餐活动。</p></div></div>
        <form class="filter-panel" @submit.prevent="searchOffers">
          <label class="field">活动名称<input v-model="offerFilters.query" placeholder="部分内容即可"></label>
          <label class="field">活动状态<select v-model="offerFilters.status"><option value="">全部状态</option><option value="scheduled">未开始</option><option value="claiming">领取中</option><option value="ended">已结束</option><option value="withdrawn">已撤回</option></select></label>
          <label class="field">目标平台账号<input v-model="offerFilters.target_account" inputmode="numeric" placeholder="留空表示不限"></label>
          <button class="btn secondary">查询</button>
        </form>
      </div>
      <StatePanel :loading="offersLoading" :error="offersError" :empty="!offers.length" text="暂时没有领取活动" @retry="loadOffers" />
      <template v-if="!offersLoading && !offersError && offers.length">
        <div class="desktop-table table-scroll">
          <table class="data-table">
            <thead><tr><th>活动</th><th>套餐 / 范围</th><th>领取时间</th><th>领取人数</th><th>状态</th><th class="action-col">操作</th></tr></thead>
            <tbody><tr v-for="item in offers" :key="item.id"><td><strong>{{ item.name }}</strong></td><td>{{ validityText(item) }}<small>{{ item.target_account || '全部平台账号' }}</small></td><td>{{ dateTime(item.claim_start_at, true) }}<small>至 {{ dateTime(item.claim_end_at, true) }}</small></td><td>{{ item.claim_count }} 人</td><td><StatusBadge :status="item.state" :label="offerStates[item.state]" /></td><td class="action-col"><router-link class="text-button" :to="`/admin/packages/${item.id}`">查看</router-link></td></tr></tbody>
          </table>
        </div>
        <div class="mobile-records"><article v-for="item in offers" :key="item.id" class="record-card stack"><div class="row between"><strong class="break">{{ item.name }}</strong><StatusBadge :status="item.state" :label="offerStates[item.state]" /></div><p class="small muted">{{ validityText(item) }} · {{ item.target_account || '全部平台账号' }}<br>{{ dateTime(item.claim_start_at) }} 至 {{ dateTime(item.claim_end_at) }}<br>已领取 {{ item.claim_count }} 人</p><router-link class="text-button" :to="`/admin/packages/${item.id}`">查看活动和领取用户</router-link></article></div>
        <PaginationBar :page="offerPage" :size="offerSize" :total="offerTotal" @change="(value) => { offerPage = value; loadOffers() }" @resize="(value) => { offerSize = value; offerPage = 1; loadOffers() }" />
      </template>
    </section>

    <section v-else class="panel records-panel">
      <div class="records-top">
        <div class="section-head"><div><h2>套餐查询</h2><p class="muted small">查询已经发放到用户账号的套餐。</p></div></div>
        <form class="filter-panel" @submit.prevent="searchRecords">
          <label class="field">平台账号<input v-model="recordFilters.query" inputmode="numeric" placeholder="部分内容即可"></label>
          <label class="field">发放方式<select v-model="recordFilters.source"><option value="">全部方式</option><option value="admin_grant">直接发放</option><option value="offer_claim">活动领取</option><option value="redemption_code">卡密兑换</option></select></label>
          <label class="field">套餐状态<select v-model="recordFilters.state"><option value="">全部状态</option><option value="active">生效中</option><option value="scheduled">待生效</option><option value="expired">已过期</option><option value="terminated">已终止</option></select></label>
          <button class="btn secondary">查询</button>
        </form>
      </div>
      <StatePanel :loading="recordsLoading" :error="recordsError" :empty="!records.length" text="暂时没有套餐记录" @retry="loadRecords" />
      <template v-if="!recordsLoading && !recordsError && records.length">
        <div class="desktop-table table-scroll"><table class="data-table"><thead><tr><th>平台账号</th><th>来源</th><th>套餐</th><th>生效 / 到期</th><th>创建时间</th><th>状态</th></tr></thead><tbody><tr v-for="item in records" :key="item.id"><td><strong>{{ item.platform_account }}</strong><small>当前注册周期 {{ item.lifecycle_no }} · 记录 #{{ item.id }}</small></td><td>{{ sourceNames[item.source] }}<small v-if="item.offer_name">{{ item.offer_name }}</small></td><td>{{ validityText(item) }}</td><td>{{ dateTime(item.starts_at, true) }}<small>至 {{ dateTime(item.expires_at, true) }}</small></td><td>{{ dateTime(item.created_at, true) }}</td><td><StatusBadge :status="item.state || ''" :label="entitlementStates[item.state || '']" /></td></tr></tbody></table></div>
        <div class="mobile-records"><article v-for="item in records" :key="item.id" class="record-card stack"><div class="row between"><strong>{{ item.platform_account }}</strong><StatusBadge :status="item.state || ''" :label="entitlementStates[item.state || '']" /></div><p class="small muted">{{ sourceNames[item.source] }}<template v-if="item.offer_name"> · {{ item.offer_name }}</template> · {{ validityText(item) }}<br>生效 {{ dateTime(item.starts_at) }}<br>到期 {{ dateTime(item.expires_at) }}<br>记录 #{{ item.id }} · 当前注册周期 {{ item.lifecycle_no }}</p></article></div>
        <PaginationBar :page="recordPage" :size="recordSize" :total="recordTotal" @change="(value) => { recordPage = value; loadRecords() }" @resize="(value) => { recordSize = value; recordPage = 1; loadRecords() }" />
      </template>
    </section>
  </div>
</template>

<style scoped>
.package-tabs { align-self: start; }
.package-form { width: min(100%, 720px); }
.delivery-methods { display: grid; gap: 10px; margin: 0; padding: 0; border: 0; }
.delivery-methods legend { margin-bottom: 10px; padding: 0; font-weight: 700; }
.delivery-options { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.delivery-options button { display: flex; align-items: center; gap: 11px; min-width: 0; padding: 14px 15px; color: var(--text); text-align: left; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-soft); cursor: pointer; }
.delivery-options button.active { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 11%, var(--surface-soft)); }
.delivery-options button > span:last-child { display: grid; gap: 4px; min-width: 0; }
.delivery-options strong { font-size: 14px; }
.delivery-options small { color: var(--muted); font-size: 12px; }
.selection-dot { width: 14px; height: 14px; flex: 0 0 14px; border: 2px solid var(--muted); border-radius: 50%; }
.active .selection-dot { border: 4px solid var(--accent); }
.filter-panel { grid-template-columns: repeat(3, minmax(0, 1fr)) auto; align-items: end; }
@media (max-width: 767px) {
  .package-tabs { width: 100%; }
  .package-tabs button { flex: 1; }
  .delivery-options button { padding: 13px 11px; }
  .filter-panel { grid-template-columns: minmax(0, 1fr); }
}
</style>
