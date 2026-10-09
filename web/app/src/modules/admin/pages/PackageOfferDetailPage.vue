<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import PaginationBar from '@/shared/components/PaginationBar.vue'
import { dateTime, errorText } from '@/shared/lib/format'
import { adminApi } from '../adapters/api'
import type { AdminPackageOffer, OfferClaim } from '../domain/types'
import { invalidateResourceCache } from '@/shared/lib/resourceCache'

const route = useRoute()
const id = String(route.params.id)
const offer = ref<AdminPackageOffer>()
const loading = ref(true)
const error = ref('')
const claims = ref<OfferClaim[]>([])
const claimsTotal = ref(0)
const claimsLoading = ref(true)
const claimsError = ref('')
const page = ref(1)
const size = ref(window.matchMedia('(min-width:768px)').matches ? 20 : 10)
const filters = reactive({ query: '', state: '' })
const acting = ref(false)

const offerStates: Record<string, string> = {
  scheduled: '未开始',
  claiming: '领取中',
  ended: '已结束',
  withdrawn: '已撤回',
}
const entitlementStates: Record<string, string> = {
  active: '生效中',
  scheduled: '待生效',
  expired: '已过期',
  terminated: '已终止',
}
const canWithdraw = computed(() =>
  offer.value ? ['scheduled', 'claiming'].includes(offer.value.state) : false,
)

async function loadOffer() {
  loading.value = true
  error.value = ''
  try {
    offer.value = await adminApi.packageOffer(id)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loading.value = false
  }
}

async function loadClaims() {
  claimsLoading.value = true
  claimsError.value = ''
  try {
    const result = await adminApi.packageOfferClaims(id, {
      ...filters,
      limit: size.value,
      offset: (page.value - 1) * size.value,
    })
    claims.value = result.claims
    claimsTotal.value = result.total
    if (result.total && (page.value - 1) * size.value >= result.total) {
      page.value = Math.ceil(result.total / size.value)
      await loadClaims()
    }
  } catch (e) {
    claimsError.value = errorText(e)
  } finally {
    claimsLoading.value = false
  }
}

async function rename() {
  if (!offer.value) return
  try {
    const result = await ElMessageBox.prompt('只修改活动名称，不会改变套餐内容和已领取权益。', '修改活动名称', {
      confirmButtonText: '保存',
      cancelButtonText: '取消',
      inputValue: offer.value.name,
      inputValidator: (value) => !!value.trim() && value.trim().length <= 100,
      inputErrorMessage: '请输入不超过100个字的活动名称',
    })
    acting.value = true
    offer.value = await adminApi.renamePackageOffer(id, result.value.trim())
    invalidateResourceCache('admin:package-offers:')
    ElMessage.success('活动名称已修改')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorText(e))
  } finally {
    acting.value = false
  }
}

async function withdraw() {
  if (!offer.value) return
  try {
    const result = await ElMessageBox.prompt(
      `已有 ${offer.value.claim_count} 个账号领取。撤回只阻止后续领取，不影响这些账号已有的套餐。撤回原因可以留空。`,
      '撤回领取活动',
      {
        confirmButtonText: '确认撤回',
        cancelButtonText: '取消',
        inputPlaceholder: '可选：填写撤回原因',
        inputValidator: (value) => value.length <= 500,
        inputErrorMessage: '撤回原因不能超过500个字',
        confirmButtonClass: 'el-button--danger',
      },
    )
    acting.value = true
    offer.value = await adminApi.withdrawPackageOffer(id, result.value.trim())
    invalidateResourceCache('admin:package-offers:')
    ElMessage.success('领取活动已撤回，已领取套餐不受影响')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorText(e))
  } finally {
    acting.value = false
  }
}

function validityText(item: {
  validity_type: string
  duration_days?: number
  fixed_expires_at?: string
  expires_at?: string
}) {
  return item.validity_type === 'duration'
    ? `${item.duration_days}天`
    : `有效至 ${dateTime(item.fixed_expires_at || item.expires_at, true)}`
}
function search() {
  page.value = 1
  void loadClaims()
}

onMounted(() => Promise.all([loadOffer(), loadClaims()]))
</script>

<template>
  <div class="content-page stack">
    <PageHeader :title="offer?.name || '领取活动详情'" back="/admin/packages?view=offers" description="查看活动设置、撤回状态和全部已领取用户。" />
    <StatePanel :loading="loading" :error="error" @retry="loadOffer" />
    <template v-if="offer && !loading">
      <section class="panel stack">
        <div class="section-head">
          <div class="row wrap"><StatusBadge :status="offer.state" :label="offerStates[offer.state]" /><span class="muted small">活动编号 {{ offer.id }}</span></div>
          <div class="row wrap"><button class="btn secondary compact" :disabled="acting" @click="rename">修改名称</button><button v-if="canWithdraw" class="btn danger compact" :disabled="acting" @click="withdraw">撤回领取</button></div>
        </div>
        <div class="offer-info">
          <div><span>套餐内容</span><strong>{{ validityText(offer) }}</strong></div>
          <div><span>领取范围</span><strong>{{ offer.target_account || '全部平台账号' }}</strong></div>
          <div><span>已领取</span><strong>{{ offer.claim_count }} 人</strong></div>
          <div><span>领取开始</span><strong>{{ dateTime(offer.claim_start_at) }}</strong></div>
          <div><span>领取截止</span><strong>{{ dateTime(offer.claim_end_at) }}</strong></div>
          <div><span>创建信息</span><strong>{{ offer.created_by_account }} · {{ dateTime(offer.created_at) }}</strong></div>
        </div>
        <p v-if="offer.state === 'withdrawn'" class="notice">撤回于 {{ dateTime(offer.withdrawn_at) }}，操作人 {{ offer.withdrawn_by_account }}<template v-if="offer.withdrawal_reason">；原因：{{ offer.withdrawal_reason }}</template>。已经领取的套餐保持不变。</p>
      </section>

      <section class="panel records-panel">
        <div class="records-top">
          <div class="section-head"><div><h2>已领取用户</h2><p class="muted small">共 {{ claimsTotal }} 个领取记录。</p></div></div>
          <form class="filter-panel claim-filters" @submit.prevent="search">
            <label class="field">平台账号<input v-model="filters.query" inputmode="numeric" placeholder="部分内容即可"></label>
            <label class="field">套餐状态<select v-model="filters.state"><option value="">全部状态</option><option value="active">生效中</option><option value="scheduled">待生效</option><option value="expired">已过期</option><option value="terminated">已终止</option></select></label>
            <button class="btn secondary">查询</button>
          </form>
        </div>
        <StatePanel :loading="claimsLoading" :error="claimsError" :empty="!claims.length" text="还没有用户领取这个活动" @retry="loadClaims" />
        <template v-if="!claimsLoading && !claimsError && claims.length">
          <div class="desktop-table table-scroll"><table class="data-table"><thead><tr><th>平台账号</th><th>领取时间</th><th>套餐</th><th>生效时间</th><th>到期时间</th><th>状态</th></tr></thead><tbody><tr v-for="item in claims" :key="item.id"><td><strong>{{ item.platform_account }}</strong><small>当前注册周期 {{ item.lifecycle_no }} · 记录 #{{ item.id }}</small></td><td>{{ dateTime(item.created_at, true) }}</td><td>{{ validityText(item) }}</td><td>{{ dateTime(item.starts_at, true) }}</td><td>{{ dateTime(item.expires_at, true) }}</td><td><StatusBadge :status="item.state || ''" :label="entitlementStates[item.state || '']" /></td></tr></tbody></table></div>
          <div class="mobile-records"><article v-for="item in claims" :key="item.id" class="record-card stack"><div class="row between"><strong>{{ item.platform_account }}</strong><StatusBadge :status="item.state || ''" :label="entitlementStates[item.state || '']" /></div><p class="small muted">领取于 {{ dateTime(item.created_at) }} · {{ validityText(item) }}<br>生效 {{ dateTime(item.starts_at) }}<br>到期 {{ dateTime(item.expires_at) }}<br>记录 #{{ item.id }} · 当前注册周期 {{ item.lifecycle_no }}</p></article></div>
          <PaginationBar :page="page" :size="size" :total="claimsTotal" @change="(value) => { page = value; loadClaims() }" @resize="(value) => { size = value; page = 1; loadClaims() }" />
        </template>
      </section>
    </template>
  </div>
</template>

<style scoped>
.offer-info { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px; }
.offer-info > div { display: grid; gap: 6px; padding: 15px; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-soft); }
.offer-info span { color: var(--muted); font-size: 12px; }
.offer-info strong { font-size: 14px; overflow-wrap: anywhere; }
.claim-filters { grid-template-columns: repeat(2, minmax(0, 1fr)) auto; align-items: end; }
@media (max-width: 767px) {
  .section-head { align-items: flex-start; flex-direction: column; }
  .offer-info { grid-template-columns: minmax(0, 1fr); }
  .claim-filters { grid-template-columns: minmax(0, 1fr); }
}
</style>
