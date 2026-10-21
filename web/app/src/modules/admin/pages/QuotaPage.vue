<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import { adminApi } from '../adapters/api'
import { dateTime, errorText } from '@/shared/lib/format'

type View = 'daily' | 'permanent'
type PermanentView = 'grant' | 'records'
type GrantScope = 'account' | 'all'
type RecordScope = 'all' | 'single' | 'bulk'
type LedgerEntry = {
  id: number
  platform_account: string
  change_type: string
  delta: number
  balance_before: number
  balance_after: number
  run_id?: string
  grant_batch_id?: string
  note?: string
  created_at: string
}

const route = useRoute()
const router = useRouter()
const view = computed<View>(() =>
  ['permanent', 'grant', 'records'].includes(String(route.query.view)) ? 'permanent' : 'daily',
)
const permanentView = computed<PermanentView>(() =>
  route.query.section === 'records' || route.query.view === 'records' ? 'records' : 'grant',
)
const grantScope = ref<GrantScope>('account')
const recordScope = ref<RecordScope>('all')
const settings = ref<Array<{ daily_limit: number; effective_at: string; created_at: string }>>([])
const dailyLimit = ref(10)
const effectiveMode = ref<'next_day' | 'immediate'>('next_day')
const settingsLoading = ref(false)
const settingsError = ref('')
const ledger = ref<LedgerEntry[]>([])
const ledgerTotal = ref(0)
const ledgerAccount = ref('')
const ledgerLoading = ref(false)
const ledgerError = ref('')
const grant = reactive({ account: '', amount: 100, note: '' })
const bulkEstimate = ref<number | null>(null)
const bulkEstimateLoading = ref(false)
const bulkEstimateError = ref('')
const createRequestID = () =>
  globalThis.crypto?.randomUUID?.() ||
  `quota-${Date.now()}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}`
const bulkRequestID = ref(createRequestID())
const busy = ref(false)

async function showView(value: View) {
  await router.replace({
    query: {
      ...route.query,
      view: value === 'daily' ? undefined : 'permanent',
      section: value === 'daily' ? undefined : route.query.section,
    },
  })
}

async function showPermanentView(value: PermanentView) {
  await router.replace({
    query: { ...route.query, view: 'permanent', section: value === 'grant' ? undefined : value },
  })
}

async function loadSettings() {
  settingsLoading.value = true
  settingsError.value = ''
  try {
    const result = await adminApi.quotaSettings()
    settings.value = result.settings
    if (settings.value.length) dailyLimit.value = settings.value[0].daily_limit
  } catch (cause) {
    settingsError.value = errorText(cause)
  } finally {
    settingsLoading.value = false
  }
}

async function loadBulkEstimate() {
  bulkEstimateLoading.value = true
  bulkEstimateError.value = ''
  try {
    bulkEstimate.value = (await adminApi.bulkQuotaGrantEstimate()).recipient_count
  } catch (cause) {
    bulkEstimateError.value = errorText(cause)
  } finally {
    bulkEstimateLoading.value = false
  }
}

async function selectGrantScope(scope: GrantScope) {
  grantScope.value = scope
  if (scope === 'all' && bulkEstimate.value === null) await loadBulkEstimate()
}

async function loadLedger() {
  ledgerLoading.value = true
  ledgerError.value = ''
  try {
    const result = await adminApi.quotaLedger({
      limit: 50,
      offset: 0,
      target_account: ledgerAccount.value.trim() || undefined,
      grant_scope: recordScope.value === 'all' ? undefined : recordScope.value,
    })
    ledger.value = result.entries
    ledgerTotal.value = result.total
  } catch (cause) {
    ledgerError.value = errorText(cause)
  } finally {
    ledgerLoading.value = false
  }
}

async function selectRecordScope(scope: RecordScope) {
  recordScope.value = scope
  await loadLedger()
}

watch(
  [view, permanentView],
  ([selectedView, selectedPermanentView]) => {
    if (selectedView === 'daily' && !settings.value.length) void loadSettings()
    if (selectedView === 'permanent' && selectedPermanentView === 'records' && !ledger.value.length)
      void loadLedger()
  },
  { immediate: true },
)

async function saveLimit() {
  try {
    await ElMessageBox.confirm(
      `确认把所有普通平台账号的每日免费额度设为 ${dailyLimit.value} 条？${effectiveMode.value === 'immediate' ? '保存后立即生效，今天已经使用的额度不会清零。' : '将在下一个北京时间零点生效。'}`,
      '确认额度设置',
    )
    busy.value = true
    const result = await adminApi.scheduleDailyQuota(dailyLimit.value, effectiveMode.value)
    ElMessage.success(
      effectiveMode.value === 'immediate'
        ? '每日免费额度已立即生效'
        : `已安排于 ${dateTime(result.effective_at)} 生效`,
    )
    await loadSettings()
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') ElMessage.error(errorText(cause))
  } finally {
    busy.value = false
  }
}

async function addQuota() {
  try {
    const account = grant.account.trim()
    if (grantScope.value === 'account' && !account) throw new Error('请输入平台账号')
    if (grantScope.value === 'all' && bulkEstimate.value === null) await loadBulkEstimate()
    const recipients = bulkEstimate.value ?? 0
    const message =
      grantScope.value === 'all'
        ? `将为当前 ${recipients} 个正常普通用户分别增加 ${grant.amount} 条永久额度，共发放 ${recipients * grant.amount} 条。新注册用户不会获得本次额度，是否继续？`
        : `确认给平台账号 ${account} 增加 ${grant.amount} 条永久额度？`
    await ElMessageBox.confirm(message, '确认增加额度')
    busy.value = true
    if (grantScope.value === 'all') {
      const result = await adminApi.bulkGrantPermanentQuota(
        bulkRequestID.value,
        grant.amount,
        grant.note.trim(),
      )
      bulkRequestID.value = createRequestID()
      bulkEstimate.value = null
      ElMessage.success(`永久额度已发放给 ${result.success_count} 个账号`)
      recordScope.value = 'bulk'
    } else {
      await adminApi.grantPermanentQuota(account, grant.amount, grant.note.trim())
      ElMessage.success('永久额度已增加')
      recordScope.value = 'single'
    }
    grant.note = ''
    ledger.value = []
    await showPermanentView('records')
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') ElMessage.error(errorText(cause))
  } finally {
    busy.value = false
  }
}

function changeTypeText(value: string, delta = 0) {
  if (value === 'run_reservation') return delta > 0 ? '发送任务返还' : '发送任务预扣'
  if (value === 'code_redemption') return '额度卡密兑换'
  return '管理员发放'
}
</script>

<template>
  <div class="content-page stack">
    <PageHeader title="额度管理" back="/admin" description="设置每日免费额度，发放永久额度并查询额度记录。" />
    <div class="pills quota-tabs" role="tablist" aria-label="额度类型">
      <button :class="{ active: view === 'daily' }" @click="showView('daily')">每日免费额度</button>
      <button :class="{ active: view === 'permanent' }" @click="showView('permanent')">永久额度</button>
    </div>

    <section v-if="view === 'daily'" class="panel form stack">
      <div><h2>每日免费额度</h2><p class="small muted">每个普通平台账号独立享有，账号内所有抖音号共享。</p></div>
      <StatePanel :loading="settingsLoading" :error="settingsError" @retry="loadSettings" />
      <template v-if="!settingsLoading && !settingsError">
        <label class="field">每日条数<input v-model.number="dailyLimit" type="number" min="0" max="100000"></label>
        <label class="field">生效时间<select v-model="effectiveMode"><option value="next_day">次日生效（推荐）</option><option value="immediate">立即生效</option></select></label>
        <p v-if="effectiveMode === 'immediate'" class="notice warn">立即生效不会清零今天已经使用的额度；降低额度后，已使用量可能暂时高于新额度。</p>
        <button class="btn" :disabled="busy" @click="saveLimit">保存额度设置</button>
        <p v-if="settings[0]" class="notice">当前或最近设置：{{ settings[0].daily_limit }} 条 · {{ dateTime(settings[0].effective_at) }} 生效</p>
      </template>
    </section>

    <template v-else>
      <div class="pills permanent-tabs" role="tablist" aria-label="永久额度内容">
        <button :class="{ active: permanentView === 'grant' }" @click="showPermanentView('grant')">额度发放</button>
        <button :class="{ active: permanentView === 'records' }" @click="showPermanentView('records')">额度记录</button>
      </div>

      <section v-if="permanentView === 'grant'" class="panel form stack">
        <div><h2>发放永久额度</h2><p class="small muted">永久有效，用完为止；发送时会先使用每日免费额度。</p></div>
        <fieldset class="scope-picker">
          <legend>发放范围</legend>
          <div class="scope-options">
            <button type="button" :class="{ active: grantScope === 'account' }" @click="selectGrantScope('account')">
              <span class="selection-dot" aria-hidden="true" />
              <span><strong>指定平台账号</strong><small>只发给一个账号</small></span>
            </button>
            <button type="button" :class="{ active: grantScope === 'all' }" @click="selectGrantScope('all')">
              <span class="selection-dot" aria-hidden="true" />
              <span><strong>全部现有普通用户</strong><small>{{ bulkEstimateLoading ? '正在统计人数' : bulkEstimate === null ? '点击后统计人数' : `当前预计 ${bulkEstimate} 人` }}</small></span>
            </button>
          </div>
        </fieldset>
        <label v-if="grantScope === 'account'" class="field">平台账号<input v-model.trim="grant.account" inputmode="numeric" required placeholder="请输入平台账号"></label>
        <p v-else class="notice">按确认时的正常普通账号生成快照；管理员、已禁用、已注销和以后注册的账号不包含在内。</p>
        <p v-if="bulkEstimateError" class="notice error" role="alert">{{ bulkEstimateError }}</p>
        <label class="field">每个账号增加条数<input v-model.number="grant.amount" type="number" min="1" max="1000000"></label>
        <label class="field">备注（选填）<input v-model="grant.note" maxlength="500"></label>
        <button class="btn" :disabled="busy || (grantScope === 'account' ? !grant.account : bulkEstimateLoading || !bulkEstimate)" @click="addQuota">{{ busy ? '正在发放…' : '发放永久额度' }}</button>
      </section>

      <section v-else class="panel records-panel">
        <div class="records-top">
          <div class="section-head"><div><h2>额度记录</h2><p class="small muted">包含管理员发放、卡密兑换和发送任务扣减，并可进入关联运行。</p></div></div>
          <div class="pills record-tabs" role="tablist" aria-label="发放记录范围">
            <button :class="{ active: recordScope === 'all' }" @click="selectRecordScope('all')">全部记录</button>
            <button :class="{ active: recordScope === 'single' }" @click="selectRecordScope('single')">单独发放</button>
            <button :class="{ active: recordScope === 'bulk' }" @click="selectRecordScope('bulk')">批量发放</button>
          </div>
          <form class="filter-panel" @submit.prevent="loadLedger"><label class="field">平台账号<input v-model.trim="ledgerAccount" inputmode="numeric" placeholder="部分内容即可"></label><button class="btn secondary">查询</button></form>
        </div>
        <StatePanel :loading="ledgerLoading" :error="ledgerError" :empty="!ledger.length" text="暂时没有额度记录" @retry="loadLedger" />
        <template v-if="!ledgerLoading && !ledgerError && ledger.length">
          <div class="desktop-table table-scroll"><table class="data-table"><thead><tr><th>时间</th><th>平台账号</th><th>来源</th><th>变化</th><th>余额</th><th>关联运行 / 备注</th></tr></thead><tbody><tr v-for="item in ledger" :key="item.id"><td>{{ dateTime(item.created_at, true) }}</td><td>{{ item.platform_account }}</td><td>{{ changeTypeText(item.change_type, item.delta) }}<small v-if="item.grant_batch_id" :title="item.grant_batch_id">批次 {{ item.grant_batch_id.slice(0, 8) }}</small></td><td>{{ item.delta > 0 ? '+' : '' }}{{ item.delta }}</td><td>{{ item.balance_before }} → {{ item.balance_after }}</td><td><RouterLink v-if="item.run_id" class="text-button" :to="`/admin/runs/${item.run_id}`">查看运行</RouterLink><small v-if="item.note">{{ item.note }}</small></td></tr></tbody></table></div>
          <div class="mobile-records"><article v-for="item in ledger" :key="item.id" class="record-card"><div class="row between"><strong>{{ item.platform_account }}</strong><span>{{ item.delta > 0 ? '+' : '' }}{{ item.delta }}条</span></div><p class="small muted">{{ changeTypeText(item.change_type, item.delta) }}<template v-if="item.grant_batch_id"><br>批次 {{ item.grant_batch_id.slice(0, 8) }}</template><br>余额 {{ item.balance_before }} → {{ item.balance_after }}<br>{{ dateTime(item.created_at) }}<template v-if="item.note"><br>{{ item.note }}</template></p><RouterLink v-if="item.run_id" class="text-button" :to="`/admin/runs/${item.run_id}`">查看关联运行</RouterLink></article></div>
          <p class="small muted">共 {{ ledgerTotal }} 条，当前显示最近 {{ ledger.length }} 条。</p>
        </template>
      </section>
    </template>
  </div>
</template>

<style scoped>
.quota-tabs,
.permanent-tabs,
.record-tabs { align-self: start; }
.permanent-tabs { margin-top: -4px; }
.form { width: min(100%, 720px); }
.scope-picker { display: grid; gap: 10px; margin: 0; padding: 0; border: 0; }
.scope-picker legend { margin-bottom: 10px; padding: 0; font-weight: 700; }
.scope-options { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.scope-options button { display: flex; align-items: center; gap: 11px; min-width: 0; padding: 14px 15px; color: var(--text); text-align: left; border: 1px solid var(--line); border-radius: 12px; background: var(--surface-soft); cursor: pointer; }
.scope-options button.active { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 11%, var(--surface-soft)); }
.scope-options button > span:last-child { display: grid; gap: 4px; min-width: 0; }
.scope-options strong { font-size: 14px; }
.scope-options small { color: var(--muted); font-size: 12px; }
.selection-dot { width: 14px; height: 14px; flex: 0 0 14px; border: 2px solid var(--muted); border-radius: 50%; }
.active .selection-dot { border: 4px solid var(--accent); }
.record-tabs { margin-bottom: 12px; }
@media (max-width: 767px) {
  .quota-tabs,
  .permanent-tabs,
  .record-tabs { width: 100%; }
  .quota-tabs button,
  .permanent-tabs button,
  .record-tabs button { flex: 1; }
  .scope-options button { padding: 13px 11px; }
}
</style>
