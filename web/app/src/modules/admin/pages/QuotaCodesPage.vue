<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import CardTypeNav from '../components/CardTypeNav.vue'
import PaginationBar from '@/shared/components/PaginationBar.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import { adminApi } from '../adapters/api'
import { copyText } from '@/shared/lib/clipboard'
import { dateTime, errorText } from '@/shared/lib/format'

type Code = {
  id: string
  masked_code: string
  code?: string
  amount: number
  status: string
  created_at: string
  redeemed_account?: string
  redeemed_at?: string
}

const desktop = window.matchMedia('(min-width:768px)').matches
const generation = reactive({ amount: 100, count: 1 })
const filters = reactive({ status: '', target_account: '', code: '' })
const codes = ref<Code[]>([])
const total = ref(0)
const page = ref(1)
const size = ref(desktop ? 50 : 10)
const loading = ref(false)
const error = ref('')
const busy = ref(false)
const showing = ref(false)
const filtersOpen = ref(false)
const mobileMode = ref<'generate' | 'records'>('records')
const revealed = reactive<Record<string, string>>({})
const activeFilterCount = computed(
  () => Object.values(filters).filter((value) => value.trim()).length,
)

function hideCodes() {
  showing.value = false
  for (const id of Object.keys(revealed)) delete revealed[id]
}

async function load() {
  loading.value = true
  error.value = ''
  hideCodes()
  try {
    const result = await adminApi.quotaCodes({
      status: filters.status || undefined,
      target_account: filters.target_account.trim() || undefined,
      code: filters.code.trim() || undefined,
      limit: size.value,
      offset: (page.value - 1) * size.value,
    })
    codes.value = result.codes.map((item) => {
      const safeItem = { ...item }
      delete safeItem.code
      return safeItem
    })
    total.value = result.total
    if (total.value > 0 && (page.value - 1) * size.value >= total.value) {
      page.value = Math.ceil(total.value / size.value)
      await load()
    }
  } catch (cause) {
    error.value = errorText(cause)
  } finally {
    loading.value = false
  }
}

async function generate() {
  if (generation.amount < 1 || generation.amount > 1_000_000 || generation.count < 1 || generation.count > 100) {
    ElMessage.warning('每张额度应为1～1000000条，生成数量应为1～100张')
    return
  }
  try {
    await ElMessageBox.confirm(
      `确认生成 ${generation.count} 张、每张 ${generation.amount} 条的永久额度卡密？`,
      '确认生成',
    )
    busy.value = true
    await adminApi.generateQuotaCodes(generation.amount, generation.count)
    ElMessage.success(`已生成${generation.count}张、每张${generation.amount}条的额度卡密`)
    mobileMode.value = 'records'
    page.value = 1
    await load()
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') ElMessage.error(errorText(cause))
  } finally {
    busy.value = false
  }
}

async function toggleCodes() {
  if (showing.value) {
    hideCodes()
    return
  }
  if (!codes.value.length) {
    showing.value = true
    return
  }
  try {
    const result = await adminApi.revealQuotaCodes(codes.value.map((item) => item.id))
    for (const item of result.codes) revealed[item.id] = item.code
    showing.value = true
  } catch (cause) {
    ElMessage.error(errorText(cause))
  }
}

async function copyForUser(item: Code) {
  try {
    const result = await adminApi.copyQuotaCode(item.id)
    if (!(await copyText(result.message))) throw new Error('浏览器未允许复制，请重试')
    ElMessage.success('已复制完整卡密及兑换说明')
  } catch (cause) {
    ElMessage.error(errorText(cause))
  }
}

async function revoke(item: Code) {
  try {
    await ElMessageBox.confirm('作废后无法恢复，已经兑换的额度不受影响。', '确认作废', {
      confirmButtonText: '确认作废',
      cancelButtonText: '取消',
      type: 'warning',
    })
    await adminApi.revokeQuotaCode(item.id)
    ElMessage.success('额度卡密已作废')
    await load()
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') ElMessage.error(errorText(cause))
  }
}

async function applyFilters() {
  page.value = 1
  filtersOpen.value = false
  await load()
}

async function clearFilters() {
  filters.status = ''
  filters.target_account = ''
  filters.code = ''
  await applyFilters()
}

async function changePage(value: number) {
  page.value = value
  await load()
}

async function changeSize(value: number) {
  size.value = value
  page.value = 1
  await load()
}

const statusText: Record<string, string> = {
  unused: '未使用',
  redeemed: '已兑换',
  revoked: '已作废',
}

void load()
</script>

<template>
  <div class="content-page stack">
    <CardTypeNav />

    <div class="codes-mobile-tabs pills" role="tablist" aria-label="额度卡密管理内容">
      <button :class="{ active: mobileMode === 'generate' }" @click="mobileMode = 'generate'">
        生成卡密
      </button>
      <button :class="{ active: mobileMode === 'records' }" @click="mobileMode = 'records'">
        卡密记录
      </button>
    </div>

    <section class="panel stack generation-panel" :class="{ 'mobile-active': mobileMode === 'generate' }">
      <div>
        <h2>生成卡密</h2>
        <p class="small muted">卡密长期有效，直到兑换或由管理员作废。</p>
      </div>
      <form class="form-grid" @submit.prevent="generate">
        <label class="field">每张额度<input v-model.number="generation.amount" type="number" min="1" max="1000000" required></label>
        <label class="field">生成数量<input v-model.number="generation.count" type="number" min="1" max="100" required></label>
        <div class="field generate-action">
          <span class="sr-only">生成操作</span>
          <button class="btn" :disabled="busy">{{ busy ? '正在生成…' : '生成卡密' }}</button>
        </div>
      </form>
    </section>

    <section class="panel records-panel records-section" :class="{ 'mobile-active': mobileMode === 'records' }">
      <div class="records-top">
        <div class="section-head">
          <div>
            <h2>卡密记录</h2>
            <p class="small muted">默认隐藏完整卡密，隐藏时仍可复制给用户。</p>
          </div>
          <button class="btn secondary compact" @click="toggleCodes">
            {{ showing ? '隐藏卡密' : '显示卡密' }}
          </button>
        </div>
        <div class="filter-shell" :class="{ active: filtersOpen || activeFilterCount > 0 }">
          <button type="button" class="mobile-filter-toggle" :aria-expanded="filtersOpen" @click="filtersOpen = !filtersOpen">
            <span><strong>筛选条件</strong><small>{{ activeFilterCount ? `已启用 ${activeFilterCount} 项` : '按状态、账号或完整卡密查询' }}</small></span>
            <span class="filter-toggle-action">{{ filtersOpen ? '收起' : '展开' }}</span>
          </button>
          <form class="filter-panel" :class="{ 'mobile-open': filtersOpen }" @submit.prevent="applyFilters">
            <label class="field">状态<select v-model="filters.status"><option value="">全部状态</option><option value="unused">未使用</option><option value="redeemed">已兑换</option><option value="revoked">已作废</option></select></label>
            <label class="field">兑换平台账号<input v-model.trim="filters.target_account" inputmode="numeric" placeholder="精确查询"></label>
            <label class="field">完整卡密<input v-model.trim="filters.code" placeholder="SPQ-XXXX-XXXX-XXXX-XXXX"></label>
            <div class="row wrap filter-actions">
              <button v-if="activeFilterCount" type="button" class="btn secondary" @click="clearFilters">清除筛选</button>
              <button class="btn secondary">查询</button>
            </div>
          </form>
        </div>
      </div>

      <StatePanel :loading="loading" :error="error" :empty="!total" @retry="load" />
      <template v-if="!loading && !error">
        <div class="desktop-table table-scroll">
          <table class="data-table">
            <thead><tr><th>卡密</th><th>额度</th><th>状态</th><th>创建时间</th><th>兑换账号</th><th>操作</th></tr></thead>
            <tbody>
              <tr v-for="item in codes" :key="item.id">
                <td><strong>{{ revealed[item.id] || item.masked_code }}</strong></td>
                <td>{{ item.amount }}条</td>
                <td><StatusBadge :status="item.status" :label="statusText[item.status]" /></td>
                <td>{{ dateTime(item.created_at, true) }}</td>
                <td><template v-if="item.redeemed_account">{{ item.redeemed_account }}<small>{{ dateTime(item.redeemed_at, true) }}</small></template><span v-else class="muted">—</span></td>
                <td><button class="text-button" @click="copyForUser(item)">复制给用户</button><br><button v-if="item.status === 'unused'" class="text-button danger" @click="revoke(item)">作废</button></td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="mobile-records">
          <article v-for="item in codes" :key="item.id" class="record-card stack">
            <div class="row between"><strong class="break">{{ revealed[item.id] || item.masked_code }}</strong><StatusBadge :status="item.status" :label="statusText[item.status]" /></div>
            <p class="small muted">{{ item.amount }}条 · 创建于 {{ dateTime(item.created_at) }}<template v-if="item.redeemed_account"><br>兑换账号 {{ item.redeemed_account }} · {{ dateTime(item.redeemed_at) }}</template></p>
            <div class="row wrap"><button class="text-button" @click="copyForUser(item)">复制给用户</button><button v-if="item.status === 'unused'" class="text-button danger" @click="revoke(item)">作废</button></div>
          </article>
        </div>
        <PaginationBar :page="page" :size="size" :total="total" @change="changePage" @resize="changeSize" />
      </template>
    </section>
  </div>
</template>

<style scoped>
.codes-mobile-tabs,
.mobile-filter-toggle {
  display: none;
}
.generate-action,
.filter-actions {
  align-self: end;
}
.generate-action .btn,
.filter-actions .btn {
  width: 100%;
}
.danger {
  color: var(--danger);
}
@media (max-width: 767px) {
  .codes-mobile-tabs {
    display: flex;
  }
  .generation-panel,
  .records-section {
    display: none;
  }
  .generation-panel.mobile-active {
    display: grid;
  }
  .records-section.mobile-active {
    display: block;
  }
  .mobile-filter-toggle {
    width: 100%;
    min-height: 68px;
    padding: 14px 16px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
    border: 0;
    color: var(--text);
    background: transparent;
    text-align: left;
  }
  .mobile-filter-toggle > span:first-child {
    min-width: 0;
    display: grid;
    gap: 4px;
  }
  .mobile-filter-toggle small {
    overflow: hidden;
    color: var(--muted);
    font-size: 11px;
    font-weight: 400;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .filter-toggle-action {
    flex: 0 0 auto;
    color: var(--primary);
    font-size: 13px;
  }
  .filter-shell {
    overflow: hidden;
    margin-bottom: 14px;
    border: 1px solid var(--line);
    border-radius: 14px;
    background: var(--surface-soft);
  }
  .filter-shell.active .mobile-filter-toggle {
    background: var(--primary-soft);
  }
  .filter-shell .filter-panel {
    margin: 0;
    border: 0;
    border-top: 1px solid var(--line);
    border-radius: 0;
    background: transparent;
  }
  .filter-panel:not(.mobile-open) {
    display: none;
  }
}
</style>
