<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '@/shared/components/PageHeader.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import { adminApi } from '../adapters/api'
import { dateTime, errorText } from '@/shared/lib/format'

type View = 'daily' | 'grant' | 'records'
type LedgerEntry = {
  id: number
  platform_account: string
  change_type: string
  delta: number
  balance_before: number
  balance_after: number
  run_id?: string
  note?: string
  created_at: string
}

const route = useRoute()
const router = useRouter()
const view = computed<View>(() => {
  const value = String(route.query.view || 'daily')
  return value === 'grant' || value === 'records' ? value : 'daily'
})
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
const busy = ref(false)

async function showView(value: View) {
  await router.replace({ query: { ...route.query, view: value === 'daily' ? undefined : value } })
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

async function loadLedger() {
  ledgerLoading.value = true
  ledgerError.value = ''
  try {
    const result = await adminApi.quotaLedger({
      limit: 50,
      offset: 0,
      target_account: ledgerAccount.value.trim() || undefined,
    })
    ledger.value = result.entries
    ledgerTotal.value = result.total
  } catch (cause) {
    ledgerError.value = errorText(cause)
  } finally {
    ledgerLoading.value = false
  }
}

watch(
  view,
  (value) => {
    if (value === 'daily' && !settings.value.length) void loadSettings()
    if (value === 'records' && !ledger.value.length) void loadLedger()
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
    await ElMessageBox.confirm(
      `确认给平台账号 ${grant.account} 增加 ${grant.amount} 条永久额度？`,
      '确认增加额度',
    )
    busy.value = true
    await adminApi.grantPermanentQuota(grant.account.trim(), grant.amount, grant.note.trim())
    ElMessage.success('永久额度已增加')
    grant.note = ''
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') ElMessage.error(errorText(cause))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="content-page stack">
    <PageHeader title="额度管理" back="/admin" description="设置每日免费额度、直接发放永久额度并查询增减记录。" />
    <div class="pills quota-tabs" role="tablist" aria-label="额度管理内容">
      <button :class="{ active: view === 'daily' }" @click="showView('daily')">每日免费额度</button>
      <button :class="{ active: view === 'grant' }" @click="showView('grant')">发放永久额度</button>
      <button :class="{ active: view === 'records' }" @click="showView('records')">额度记录</button>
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

    <section v-else-if="view === 'grant'" class="panel form stack">
      <div><h2>发放永久额度</h2><p class="small muted">永久有效，用完为止；发送时会先使用每日免费额度。</p></div>
      <label class="field">平台账号<input v-model.trim="grant.account" inputmode="numeric" required></label>
      <label class="field">增加条数<input v-model.number="grant.amount" type="number" min="1" max="1000000"></label>
      <label class="field">备注（选填）<input v-model="grant.note" maxlength="500"></label>
      <button class="btn" :disabled="busy || !grant.account" @click="addQuota">发放永久额度</button>
    </section>

    <section v-else class="panel records-panel">
      <div class="records-top">
        <div class="section-head"><div><h2>额度记录</h2><p class="small muted">包含管理员发放、卡密兑换和发送任务扣减，并可进入关联运行。</p></div></div>
        <form class="filter-panel" @submit.prevent="loadLedger"><label class="field">平台账号<input v-model.trim="ledgerAccount" inputmode="numeric" placeholder="部分内容即可"></label><button class="btn secondary">查询</button></form>
      </div>
      <StatePanel :loading="ledgerLoading" :error="ledgerError" :empty="!ledger.length" text="暂时没有额度记录" @retry="loadLedger" />
      <template v-if="!ledgerLoading && !ledgerError && ledger.length">
        <div class="desktop-table table-scroll"><table class="data-table"><thead><tr><th>时间</th><th>平台账号</th><th>变化</th><th>余额</th><th>关联运行 / 备注</th></tr></thead><tbody><tr v-for="item in ledger" :key="item.id"><td>{{ dateTime(item.created_at, true) }}</td><td>{{ item.platform_account }}</td><td>{{ item.delta > 0 ? '+' : '' }}{{ item.delta }}</td><td>{{ item.balance_before }} → {{ item.balance_after }}</td><td><RouterLink v-if="item.run_id" class="text-button" :to="`/admin/runs/${item.run_id}`">查看运行</RouterLink><small v-if="item.note">{{ item.note }}</small></td></tr></tbody></table></div>
        <div class="mobile-records"><article v-for="item in ledger" :key="item.id" class="record-card"><div class="row between"><strong>{{ item.platform_account }}</strong><span>{{ item.delta > 0 ? '+' : '' }}{{ item.delta }}条</span></div><p class="small muted">余额 {{ item.balance_before }} → {{ item.balance_after }}<br>{{ dateTime(item.created_at) }}<template v-if="item.note"><br>{{ item.note }}</template></p><RouterLink v-if="item.run_id" class="text-button" :to="`/admin/runs/${item.run_id}`">查看关联运行</RouterLink></article></div>
        <p class="small muted">共 {{ ledgerTotal }} 条，当前显示最近 {{ ledger.length }} 条。</p>
      </template>
    </section>
  </div>
</template>

<style scoped>
.quota-tabs {
  align-self: start;
}
.form {
  width: min(100%, 720px);
}
</style>
