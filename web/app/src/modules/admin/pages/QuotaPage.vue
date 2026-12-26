<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import PlanTierTable from '@/modules/subscription/components/PlanTierTable.vue'
import type { PlanTierConfig } from '@/modules/subscription/domain/types'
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
const tiers = ref<PlanTierConfig[]>([])
const tierSnapshots = ref<Record<string, string>>({})
const tierSnapshotKey = (tier: PlanTierConfig) =>
  JSON.stringify([
    tier.display_name.trim(),
    Number(tier.daily_target_limit),
    Number(tier.daily_scheduled_runs),
    Number(tier.max_douyin_accounts),
    Number(tier.queue_priority),
    Boolean(tier.enabled),
    Number(tier.sort_order),
  ])
const dirtyTierCodes = computed<Record<string, boolean>>(() => {
  const map: Record<string, boolean> = {}
  for (const tier of tiers.value) {
    const snap = tierSnapshots.value[tier.tier_code]
    map[tier.tier_code] = snap !== undefined && tierSnapshotKey(tier) !== snap
  }
  return map
})
const tierEffectiveMode = ref<'next_day' | 'immediate'>('next_day')
const previewAsUser = ref(false)
const previewTiers = computed(() => tiers.value.filter((t) => t.enabled))
const savingTier = ref('')
const showNewTier = ref(false)
const creatingTier = ref(false)
const newTier = reactive({
  display_name: '',
  daily_target_limit: 50,
  max_douyin_accounts: 3,
  daily_scheduled_runs: 2,
  queue_priority: 70,
})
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
    const tierResult = await adminApi.planTiers()
    tiers.value = tierResult.tiers
    const snaps: Record<string, string> = {}
    for (const tier of tierResult.tiers) {
      snaps[tier.tier_code] = tierSnapshotKey(tier)
    }
    tierSnapshots.value = snaps
  } catch (cause) {
    settingsError.value = errorText(cause)
  } finally {
    settingsLoading.value = false
  }
}

async function addTier() {
  const name = newTier.display_name.trim()
  if (!name) {
    ElMessage.warning('请填写套餐名称')
    return
  }
  creatingTier.value = true
  try {
    await adminApi.createPlanTier({
      display_name: name,
      daily_target_limit: Number(newTier.daily_target_limit),
      max_douyin_accounts: Number(newTier.max_douyin_accounts),
      daily_scheduled_runs: Number(newTier.daily_scheduled_runs),
      queue_priority: Number(newTier.queue_priority),
    })
    newTier.display_name = ''
    showNewTier.value = false
    ElMessage.success(`已新增套餐「${name}」`)
    await loadSettings()
  } catch (cause) {
    ElMessage.error(errorText(cause))
  } finally {
    creatingTier.value = false
  }
}

async function saveTier(tier: PlanTierConfig) {
  savingTier.value = tier.tier_code
  try {
    const updated = await adminApi.updatePlanTier(tier.tier_code, {
      display_name: tier.display_name.trim(),
      daily_target_limit: Number(tier.daily_target_limit),
      daily_scheduled_runs: Number(tier.daily_scheduled_runs),
      max_douyin_accounts: Number(tier.max_douyin_accounts),
      queue_priority: Number(tier.queue_priority),
      enabled: tier.enabled,
      sort_order: tier.sort_order,
      effective_mode: tierEffectiveMode.value,
    })
    ElMessage.success(
      tierEffectiveMode.value === 'immediate'
        ? `「${updated.display_name}」已立即生效`
        : `「${updated.display_name}」已保存，将于 ${dateTime(updated.pending_change?.effective_at)} 生效`,
    )
    await loadSettings()
  } catch (cause) {
    ElMessage.error(errorText(cause))
  } finally {
    savingTier.value = ''
  }
}

async function toggleTierEnabled(tier: PlanTierConfig) {
  if (tier.is_default) return
  tier.enabled = !tier.enabled
  await saveTier(tier)
}

async function removeTier(tier: PlanTierConfig) {
  if (tier.is_default || (tier.usage_count || 0) > 0) return
  try {
    await ElMessageBox.confirm(
      `确认删除套餐「${tier.display_name}」？删除后无法恢复。`,
      '确认删除套餐',
      { confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning' },
    )
    savingTier.value = tier.tier_code
    await adminApi.deletePlanTier(tier.tier_code)
    ElMessage.success(`已删除「${tier.display_name}」`)
    await loadSettings()
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') ElMessage.error(errorText(cause))
  } finally {
    savingTier.value = ''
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
    if (selectedView === 'daily' && !tiers.value.length) void loadSettings()
    if (selectedView === 'permanent' && selectedPermanentView === 'records' && !ledger.value.length)
      void loadLedger()
  },
  { immediate: true },
)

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
    <PageHeader title="额度管理" back="/admin" description="管理套餐档位权益，发放永久额度并查询额度记录。" />
    <div class="pills quota-tabs" role="tablist" aria-label="额度类型">
      <button :class="{ active: view === 'daily' }" @click="showView('daily')">套餐权益</button>
      <button :class="{ active: view === 'permanent' }" @click="showView('permanent')">永久额度</button>
    </div>

    <template v-if="view === 'daily'">
      <section class="panel stack">
        <div class="row between wrap">
          <div>
            <h2>套餐档位配置</h2>
            <p class="small muted">
              所有当前有效档位（含默认免费版）对每一项权益各自取最大值生效；调高免费版每日条数即可做节假日全员免费，设为 0 则关闭免费模式。
            </p>
          </div>
          <div class="tier-toolbar">
            <button
              type="button"
              class="btn secondary"
              @click="previewAsUser = !previewAsUser"
            >
              {{ previewAsUser ? '返回编辑' : '用户视角预览' }}
            </button>
            <button
              v-if="!previewAsUser"
              type="button"
              class="btn"
              @click="showNewTier = !showNewTier"
            >
              {{ showNewTier ? '收起' : '+ 新增套餐' }}
            </button>
          </div>
        </div>

        <p v-if="previewAsUser" class="notice">
          当前为普通用户可见效果（仅展示已启用档位；高亮行模拟用户当前所在档位）。
        </p>

        <div v-if="!previewAsUser" class="effective-mode-bar">
          <label class="effective-mode-label">
            <span>保存生效时间</span>
            <select v-model="tierEffectiveMode">
              <option value="next_day">次日零点生效（默认）</option>
              <option value="immediate">立即生效</option>
            </select>
          </label>
          <p v-if="tierEffectiveMode === 'immediate'" class="small muted">
            立即生效不会清零今日已用额度；调低后已用量可能暂时高于新上限。
          </p>
        </div>

        <form v-if="showNewTier && !previewAsUser" class="new-tier-bar" @submit.prevent="addTier">
          <label class="field">套餐名称<input v-model.trim="newTier.display_name" maxlength="40" required placeholder="例如 超级会员 / 工作室版"></label>
          <label class="field">每日条数（条）<input v-model.number="newTier.daily_target_limit" type="number" min="0" max="10000" required></label>
          <label class="field">绑定抖音号（1–50）<input v-model.number="newTier.max_douyin_accounts" type="number" min="1" max="50" required></label>
          <label class="field">每日定时（1–10次）<input v-model.number="newTier.daily_scheduled_runs" type="number" min="1" max="10" required></label>
          <label class="field">队列优先级（0–100）<input v-model.number="newTier.queue_priority" type="number" min="0" max="100" required></label>
          <button type="submit" class="btn new-tier-submit" :disabled="creatingTier">
            {{ creatingTier ? '添加中…' : '添加' }}
          </button>
        </form>

        <StatePanel :loading="settingsLoading" :error="settingsError" @retry="loadSettings" />
        <PlanTierTable
          v-if="!settingsLoading && !settingsError"
          :tiers="previewAsUser ? previewTiers : tiers"
          :editable="!previewAsUser"
          :current-tier-code="previewAsUser ? 'free' : ''"
          :saving-code="savingTier"
          :dirty-codes="dirtyTierCodes"
          @save="saveTier"
          @toggle="toggleTierEnabled"
          @remove="removeTier"
        />
      </section>
    </template>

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
.new-tier-bar {
  display: grid;
  grid-template-columns: 1.6fr repeat(4, 1fr) auto;
  gap: 10px;
  align-items: end;
  padding: 14px;
  border: 1px dashed var(--primary-border);
  border-radius: 12px;
  background: var(--surface-soft);
}

.new-tier-submit {
  min-height: 44px;
  white-space: nowrap;
}

.tier-toolbar {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.effective-mode-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px 14px;
}

.effective-mode-label {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--text-secondary);
}

.effective-mode-label select {
  min-height: 36px;
  padding: 4px 10px;
  font-size: 13px;
}

@media (max-width: 900px) {
  .new-tier-bar {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .new-tier-bar .field:first-child,
  .new-tier-submit {
    grid-column: 1 / -1;
  }
}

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
