<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import CardTypeNav from '../components/CardTypeNav.vue'
import StatePanel from '@/shared/components/StatePanel.vue'
import PaginationBar from '@/shared/components/PaginationBar.vue'
import StatusBadge from '@/shared/components/StatusBadge.vue'
import DateTimeField from '@/shared/components/DateTimeField.vue'
import { usePageQuery } from '@/shared/composables/usePageQuery'
import { useResource } from '@/shared/composables/useResource'
import { copyText } from '@/shared/lib/clipboard'
import { dateTime, errorText } from '@/shared/lib/format'
import { adminApi } from '../adapters/api'
import type { RedemptionCode } from '../domain/types'

const query = usePageQuery(window.matchMedia('(min-width:768px)').matches ? 50 : 10)
const filters = reactive({
  status: query.field('status'),
  tier_code: query.field('tier_code'),
  duration_days: query.field('duration_days'),
  target_account: query.field('target_account'),
  code: query.field('code'),
  created_from: localInput(query.field('created_from')),
  created_to: localInput(query.field('created_to')),
})
const { data, error, loading, load } = useResource(
  async () => {
    const params: Record<string, string | number> = { ...query.params.value }
    for (const name of [
      'status',
      'tier_code',
      'duration_days',
      'target_account',
      'code',
      'created_from',
      'created_to',
    ]) {
      const value = query.field(name)
      if (value) params[name] = value
    }
  const page = await adminApi.redemptionCodes(params)
  page.codes = page.codes.map((item) => {
    const safeItem = { ...item }
    delete safeItem.code
    return safeItem
  })
  if (page.total > 0 && query.params.value.offset >= page.total)
    void query.set({ page: Math.ceil(page.total / query.size.value) }, false)
  return page
  },
  { codes: [] as RedemptionCode[], total: 0 },
  0,
  undefined,
  {
    key: () => `admin:codes:${query.route.fullPath}`,
    staleTime: 30_000,
  },
)

const allPaidTiers = ref<Array<{ tier_code: string; display_name: string; enabled: boolean }>>([
  { tier_code: 'member', display_name: '会员', enabled: true },
])
const paidTiers = computed(() => allPaidTiers.value.filter((t) => t.enabled))
const tierNameMap = computed(() => {
  const map: Record<string, string> = {}
  for (const t of allPaidTiers.value) map[t.tier_code] = t.display_name
  return map
})
const generation = reactive({ tier_code: 'member', duration: '30', customDays: 30, count: 1 })
const generating = ref(false)
const showing = ref(false)
const mobileMode = ref<'generate' | 'records'>('records')
const filtersOpen = ref(false)
const revealed = reactive<Record<string, string>>({})

async function loadPaidTiers() {
  try {
    const res = await adminApi.planTiers()
    const list = res.tiers.filter((t) => !t.is_default)
    if (list.length) {
      allPaidTiers.value = list
      const enabled = list.filter((t) => t.enabled)
      if (enabled.length && !enabled.some((t) => t.tier_code === generation.tier_code)) {
        generation.tier_code = enabled[0].tier_code
      }
    }
  } catch {
    // keep fallback
  }
}
onMounted(loadPaidTiers)

function tierLabel(item: RedemptionCode) {
  return item.tier_name || (item.tier_code && tierNameMap.value[item.tier_code]) || item.tier_code || '会员'
}

const generationDays = computed(() =>
  generation.duration === 'custom' ? generation.customDays : Number(generation.duration),
)
const activeFilterCount = computed(
  () => Object.values(filters).filter((value) => String(value || '').trim()).length,
)

watch(
  () => query.route.fullPath,
  () => refresh(),
)

function localInput(value: string) {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat('sv-SE', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
    .format(date)
    .replace(' ', 'T')
}

function iso(value: string) {
  return value ? new Date(value + ':00+08:00').toISOString() : undefined
}

async function applyFilters() {
  await query.set({
    status: filters.status || undefined,
    tier_code: filters.tier_code || undefined,
    duration_days: filters.duration_days || undefined,
    target_account: filters.target_account.trim() || undefined,
    code: filters.code.trim() || undefined,
    created_from: iso(filters.created_from),
    created_to: iso(filters.created_to),
  })
  filtersOpen.value = false
}

async function clearFilters() {
  for (const name of Object.keys(filters) as (keyof typeof filters)[]) filters[name] = ''
  filtersOpen.value = false
  await query.set({
    status: undefined,
    tier_code: undefined,
    duration_days: undefined,
    target_account: undefined,
    code: undefined,
    created_from: undefined,
    created_to: undefined,
  })
}

async function refresh() {
  hideCodes()
  await load()
}

async function generate() {
  if (
    generationDays.value < 1 ||
    generationDays.value > 365 ||
    generation.count < 1 ||
    generation.count > 100
  ) {
    ElMessage.warning('套餐天数应为1～365天，生成数量应为1～100张')
    return
  }
  if (!paidTiers.value.length) {
    ElMessage.warning('暂无已启用的付费套餐档位，请先在套餐权益中启用档位')
    return
  }
  generating.value = true
  try {
    await adminApi.generateRedemptionCodes(
      generationDays.value,
      generation.count,
      generation.tier_code,
    )
    const selectedName = tierNameMap.value[generation.tier_code] || generation.tier_code
    ElMessage.success(`已生成${generation.count}张${generationDays.value}天「${selectedName}」套餐卡密`)
    mobileMode.value = 'records'
    await refresh()
  } catch (e) {
    ElMessage.error(errorText(e))
  } finally {
    generating.value = false
  }
}

async function toggleCodes() {
  if (showing.value) {
    hideCodes()
    return
  }
  if (!data.value.codes.length) {
    showing.value = true
    return
  }
  try {
    const response = await adminApi.revealRedemptionCodes(data.value.codes.map((item) => item.id))
    for (const item of response.codes) if (item.code) revealed[item.id] = item.code
    showing.value = true
  } catch (e) {
    ElMessage.error(errorText(e))
  }
}

function hideCodes() {
  showing.value = false
  for (const id of Object.keys(revealed)) delete revealed[id]
}

async function copyForUser(item: RedemptionCode) {
  try {
    const result = await adminApi.copyRedemptionCode(item.id)
    if (!(await copyText(result.message))) throw new Error('浏览器未允许复制，请重试')
    ElMessage.success('已复制完整卡密及兑换说明')
  } catch (e) {
    ElMessage.error(errorText(e))
  }
}

async function revoke(item: RedemptionCode) {
  try {
    await ElMessageBox.confirm('作废后这张卡密将永久不能兑换，确认继续？', '作废卡密', {
      confirmButtonText: '确认作废',
      cancelButtonText: '取消',
      type: 'warning',
    })
    await adminApi.revokeRedemptionCode(item.id)
    ElMessage.success('卡密已作废')
    await refresh()
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorText(e))
  }
}

const statusText: Record<string, string> = {
  unused: '未使用',
  redeemed: '已兑换',
  revoked: '已作废',
}
</script>

<template>
  <div class="stack">
    <CardTypeNav />

    <div class="codes-mobile-tabs pills" role="tablist" aria-label="卡密管理内容">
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
        <p class="small muted" style="margin-top: 6px">卡密长期有效，直到兑换或由管理员作废。</p>
      </div>
      <form class="form-grid" @submit.prevent="generate">
        <label class="field"
          >套餐档位
          <select v-model="generation.tier_code" :disabled="!paidTiers.length">
            <option v-for="tier in paidTiers" :key="tier.tier_code" :value="tier.tier_code">
              {{ tier.display_name }}
            </option>
          </select>
        </label>
        <label class="field"
          >套餐时长
          <select v-model="generation.duration">
            <option value="7">7天</option>
            <option value="30">30天</option>
            <option value="90">90天</option>
            <option value="custom">自定义</option>
          </select>
        </label>
        <label v-if="generation.duration === 'custom'" class="field"
          >自定义天数
          <input v-model.number="generation.customDays" type="number" min="1" max="365" required>
        </label>
        <label class="field"
          >生成数量
          <input v-model.number="generation.count" type="number" min="1" max="100" required>
        </label>
        <div class="field generate-action">
          <span class="sr-only">生成操作</span
          ><button class="btn" :disabled="generating">
            {{ generating ? '正在生成…' : '生成卡密' }}
          </button>
        </div>
      </form>
    </section>

    <section
      class="panel records-panel records-section"
      :class="{ 'mobile-active': mobileMode === 'records' }"
    >
      <div class="records-top">
        <div class="section-head">
          <div>
            <h2>全部卡密</h2>
            <p class="small muted">默认隐藏完整卡密，隐藏时仍可复制给用户。</p>
          </div>
          <div class="row wrap records-actions">
            <button class="btn secondary compact" @click="toggleCodes">
              {{ showing ? '隐藏卡密' : '显示卡密' }}
            </button>
          </div>
        </div>
        <div class="filter-shell" :class="{ active: filtersOpen || activeFilterCount > 0 }">
          <button
            type="button"
            class="mobile-filter-toggle"
            :aria-expanded="filtersOpen"
            @click="filtersOpen = !filtersOpen"
          >
            <span>
              <strong>筛选条件</strong>
              <small>{{ activeFilterCount ? `已启用 ${activeFilterCount} 项` : '按状态、档位、天数、账号或时间查询' }}</small>
            </span>
            <span class="filter-toggle-action">{{ filtersOpen ? '收起' : '展开' }}</span>
          </button>
          <form class="filter-panel" :class="{ 'mobile-open': filtersOpen }" @submit.prevent="applyFilters">
            <label class="field"
              >状态<select v-model="filters.status">
                <option value="">全部状态</option>
                <option value="unused">未使用</option>
                <option value="redeemed">已兑换</option>
                <option value="revoked">已作废</option>
              </select></label
            >
            <label class="field"
              >套餐档位<select v-model="filters.tier_code">
                <option value="">全部档位</option>
                <option v-for="tier in allPaidTiers" :key="tier.tier_code" :value="tier.tier_code">
                  {{ tier.display_name }}{{ tier.enabled ? '' : '（已停用）' }}
                </option>
              </select></label
            >
            <label class="field"
              >套餐天数<input
                v-model="filters.duration_days"
                type="number"
                min="1"
                max="365"
                placeholder="全部天数"
            ></label>
            <label class="field"
              >兑换平台账号<input
                v-model="filters.target_account"
                inputmode="numeric"
                placeholder="精确查询"
            ></label>
            <label class="field"
              >完整卡密<input v-model="filters.code" placeholder="SPK-XXXX-XXXX-XXXX-XXXX"
            ></label>
            <DateTimeField v-model="filters.created_from" label="创建开始时间" />
            <DateTimeField
              v-model="filters.created_to"
              label="创建结束时间"
              :min="filters.created_from"
            />
            <div class="row wrap filter-actions">
              <button v-if="activeFilterCount" type="button" class="btn secondary" @click="clearFilters">
                清除筛选
              </button>
              <button class="btn secondary">查询</button>
            </div>
          </form>
        </div>
      </div>
      <StatePanel :loading="loading" :error="error" :empty="!data.total" @retry="refresh" />
      <template v-if="!loading && !error">
        <div class="desktop-table table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>卡密</th>
                <th>套餐</th>
                <th>状态</th>
                <th>创建时间</th>
                <th>兑换账号</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in data.codes" :key="item.id">
                <td>
                  <strong>{{ revealed[item.id] || item.masked_code }}</strong>
                </td>
                <td>{{ tierLabel(item) }} · {{ item.duration_days }}天</td>
                <td><StatusBadge :status="item.status" :label="statusText[item.status]" /></td>
                <td>{{ dateTime(item.created_at, true) }}</td>
                <td>
                  <template v-if="item.redeemed_account"
                    >
{{ item.redeemed_account
                    }}<small
                      >注册周期 {{ item.redeemed_lifecycle_no }} ·
                      {{ dateTime(item.redeemed_at, true) }}</small
                    >
</template
                  ><span v-else class="muted">—</span>
                </td>
                <td>
                  <button class="text-button" @click="copyForUser(item)">复制给用户</button
                  ><br><button
                    v-if="item.status === 'unused'"
                    class="text-button danger"
                    @click="revoke(item)"
                  >
                    作废
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="mobile-records">
          <article v-for="item in data.codes" :key="item.id" class="record-card stack">
            <div class="row between">
              <strong class="break">{{ revealed[item.id] || item.masked_code }}</strong
              ><StatusBadge :status="item.status" :label="statusText[item.status]" />
            </div>
            <p class="small muted">
              {{ tierLabel(item) }} · {{ item.duration_days }}天 · 创建于 {{ dateTime(item.created_at)
              }}<template v-if="item.redeemed_account"
                >
<br>兑换账号 {{ item.redeemed_account }} · 注册周期
                {{ item.redeemed_lifecycle_no }}<br>兑换于
                {{ dateTime(item.redeemed_at) }}
</template
              >
            </p>
            <div class="row wrap">
              <button class="text-button" @click="copyForUser(item)">复制给用户</button
              ><button
                v-if="item.status === 'unused'"
                class="text-button danger"
                @click="revoke(item)"
              >
                作废
              </button>
            </div>
          </article>
        </div>
        <PaginationBar
          :page="query.page.value"
          :size="query.size.value"
          :total="data.total"
          @change="(v) => query.set({ page: v }, false)"
          @resize="(v) => query.set({ size: v })"
        />
      </template>
    </section>
  </div>
</template>

<style scoped>
.codes-mobile-tabs,
.mobile-filter-toggle {
  display: none;
}
.generate-action {
  align-self: end;
}
.generate-action .btn {
  width: 100%;
}
.filter-actions {
  align-self: end;
}
.filter-actions .btn {
  flex: 1;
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
  .section-head {
    align-items: flex-start;
  }
  .records-actions {
    justify-content: flex-end;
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
