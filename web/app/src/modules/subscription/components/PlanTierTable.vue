<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { PlanTierConfig } from '../domain/types'

const props = withDefaults(
  defineProps<{
    tiers: PlanTierConfig[]
    editable?: boolean
    currentTierCode?: string
    savingCode?: string
    dirtyCodes?: Record<string, boolean>
    tierExpiries?: Record<string, string>
    longTermAuthorized?: boolean
    unlimited?: boolean
  }>(),
  {
    editable: false,
    currentTierCode: '',
    savingCode: '',
    dirtyCodes: () => ({}),
    tierExpiries: () => ({}),
    longTermAuthorized: false,
    unlimited: false,
  },
)

function shortDate(value: string) {
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return ''
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(d)
}

function tierExpiryLabel(tier: PlanTierConfig) {
  if (props.unlimited) return ''
  if (tier.is_default) return tier.daily_target_limit > 0 ? '长期有效' : '暂未开放'
  const expiry = props.tierExpiries[tier.tier_code]
  if (expiry) return `至 ${shortDate(expiry)}`
  if (props.longTermAuthorized && props.currentTierCode === tier.tier_code) return '长期授权'
  return '未开通'
}

function isTierHeld(tier: PlanTierConfig) {
  if (props.unlimited) return false
  if (tier.is_default) return false
  return Boolean(
    props.tierExpiries[tier.tier_code] ||
      (props.longTermAuthorized && props.currentTierCode === tier.tier_code),
  )
}

const emit = defineEmits<{
  save: [tier: PlanTierConfig]
  toggle: [tier: PlanTierConfig]
  remove: [tier: PlanTierConfig]
}>()

const scrollEl = ref<HTMLElement | null>(null)
const hasOverflow = ref(false)
const canScrollRight = ref(false)
let resizeObserver: ResizeObserver | null = null

function updateScrollCue() {
  const el = scrollEl.value
  if (!el) return
  const overflow = el.scrollWidth > el.clientWidth + 2
  hasOverflow.value = overflow
  canScrollRight.value = overflow && el.scrollLeft + el.clientWidth < el.scrollWidth - 2
}

onMounted(() => {
  void nextTick(updateScrollCue)
  if (typeof ResizeObserver !== 'undefined' && scrollEl.value) {
    resizeObserver = new ResizeObserver(updateScrollCue)
    resizeObserver.observe(scrollEl.value)
  }
  window.addEventListener('resize', updateScrollCue, { passive: true })
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  window.removeEventListener('resize', updateScrollCue)
})

watch(
  () => [props.tiers.length, props.editable],
  () => void nextTick(updateScrollCue),
)
</script>

<template>
  <div class="tier-table-shell">
    <div v-if="hasOverflow" class="scroll-cue" :class="{ end: !canScrollRight }">
      <span>{{ canScrollRight ? '← 左右滑动查看全部列 →' : '← 向左滑回套餐名称' }}</span>
    </div>
    <div class="tier-frame" :class="{ 'has-more-right': canScrollRight }">
      <div ref="scrollEl" class="table-scroll tier-matrix-wrap" @scroll="updateScrollCue">
      <table class="data-table tier-matrix" :class="{ readonly: !editable }">
        <thead>
          <tr>
            <th class="col-name sticky-col">套餐名称</th>
            <th class="col-num">
              <span class="th-title">每日条数</span>
              <small class="th-hint">条 / 天</small>
            </th>
            <th class="col-num">
              <span class="th-title">绑定抖音号</span>
              <small class="th-hint">上限 / 个</small>
            </th>
            <th class="col-num">
              <span class="th-title">每日定时</span>
              <small class="th-hint">上限 / 次</small>
            </th>
            <th class="col-num">
              <span class="th-title">队列优先级</span>
              <small class="th-hint">越大越先</small>
            </th>
            <template v-if="editable">
              <th class="col-status">状态</th>
              <th class="col-actions">操作</th>
            </template>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="tier in tiers"
            :key="tier.tier_code"
            :class="{
              disabled: editable && !tier.enabled,
              current: !editable && currentTierCode === tier.tier_code,
            }"
          >
            <td class="sticky-col name-cell">
              <template v-if="editable">
                <input
                  v-model="tier.display_name"
                  class="cell-input name-input"
                  maxlength="40"
                  :aria-label="`${tier.display_name}名称`"
                >
                <small class="meta-line mono muted">
                  {{ tier.is_default ? '默认基础档' : tier.tier_code }}
                  <template v-if="tier.usage_count"> · 已被引用 {{ tier.usage_count }}</template>
                </small>
                <small v-if="tier.pending_change" class="pending-line">
                  <template v-if="!tier.pending_change.enabled">次日 00:00 停用</template>
                  <template v-else>次日 00:00 → {{ tier.pending_change.daily_target_limit }}条/{{ tier.pending_change.max_douyin_accounts }}号/{{ tier.pending_change.daily_scheduled_runs }}次/优{{ tier.pending_change.queue_priority }}</template>
                </small>
              </template>
              <template v-else>
                <div class="tier-readonly-name">
                  <div class="tier-label">
                    <strong>{{ tier.display_name }}</strong>
                    <span v-if="currentTierCode === tier.tier_code" class="tier-tag current">当前</span>
                    <span v-else-if="isTierHeld(tier)" class="tier-tag held">生效中</span>
                    <span v-else-if="tier.is_default" class="tier-tag">默认</span>
                  </div>
                  <small
                    v-if="tierExpiryLabel(tier)"
                    class="tier-expiry"
                    :class="{ active: isTierHeld(tier) || (tier.is_default && tier.daily_target_limit > 0) }"
                  >
                    {{ tierExpiryLabel(tier) }}
                  </small>
                </div>
              </template>
            </td>

            <td class="num-cell">
              <input
                v-if="editable"
                v-model.number="tier.daily_target_limit"
                class="cell-input num-input"
                type="number"
                min="0"
                max="10000"
                title="范围 0–10000 条/天（0 表示关闭）"
                aria-label="每日条数（条/天）"
              >
              <span v-else class="num-text">
                {{ tier.daily_target_limit > 0 ? `${tier.daily_target_limit} 条` : '已关闭' }}
              </span>
            </td>

            <td class="num-cell">
              <input
                v-if="editable"
                v-model.number="tier.max_douyin_accounts"
                class="cell-input num-input"
                type="number"
                min="1"
                max="50"
                title="范围 1–50 个抖音号"
                aria-label="绑定抖音号上限（个）"
              >
              <span v-else class="num-text">{{ tier.max_douyin_accounts }} 个</span>
            </td>

            <td class="num-cell">
              <input
                v-if="editable"
                v-model.number="tier.daily_scheduled_runs"
                class="cell-input num-input"
                type="number"
                min="1"
                max="10"
                title="范围 1–10 次/天"
                aria-label="每日定时次数上限（次）"
              >
              <span v-else class="num-text">{{ tier.daily_scheduled_runs }} 次</span>
            </td>

            <td class="num-cell">
              <input
                v-if="editable"
                v-model.number="tier.queue_priority"
                class="cell-input num-input"
                type="number"
                min="0"
                max="100"
                title="范围 0–100，数字越大越先执行"
                aria-label="队列优先级"
              >
              <span v-else class="num-text">{{ tier.queue_priority }}</span>
            </td>

            <template v-if="editable">
              <td class="status-cell">
                <div class="status-control">
                  <span v-if="tier.is_default" class="badge good">默认启用</span>
                  <button
                    v-else
                    type="button"
                    class="badge toggle-badge"
                    :class="tier.enabled ? 'good' : 'neutral'"
                    :disabled="savingCode === tier.tier_code"
                    @click="emit('toggle', tier)"
                  >
                    {{ tier.enabled ? '启用中' : '已停用' }}
                  </button>
                </div>
              </td>
              <td class="actions-cell">
                <div class="row-actions">
                  <button
                    type="button"
                    class="text-button"
                    :disabled="savingCode === tier.tier_code || !dirtyCodes[tier.tier_code]"
                    :title="dirtyCodes[tier.tier_code] ? '保存该档位修改' : '当前行未修改'"
                    @click="emit('save', tier)"
                  >
                    {{ savingCode === tier.tier_code ? '保存中' : '保存' }}
                  </button>
                  <button
                    v-if="!tier.is_default"
                    type="button"
                    class="text-button danger"
                    :disabled="savingCode === tier.tier_code || (tier.usage_count || 0) > 0"
                    :title="
                      (tier.usage_count || 0) > 0
                        ? '已被发放记录/活动/卡密引用，请改为停用'
                        : '删除该套餐档位'
                    "
                    @click="emit('remove', tier)"
                  >
                    删除
                  </button>
                </div>
              </td>
            </template>
          </tr>
        </tbody>
      </table>
      </div>
    </div>
    <ul class="tier-footnotes">
      <li><strong>多档并存取最高：</strong>同时拥有多个生效档位（含默认档）时，每项权益各自取最大值。</li>
      <li><strong>同档续费自动顺延：</strong>如当前档位还剩 20 天，再续 10 天即延至 30 天；不同档位各自计时，互不覆盖。</li>
      <li><strong>队列优先级：</strong>同一时间多个任务排队发送时，数字越大越先执行。</li>
    </ul>
  </div>
</template>

<style scoped>
.tier-table-shell {
  display: grid;
  gap: 8px;
  min-width: 0;
}

.scroll-cue {
  display: flex;
  justify-content: flex-end;
  font-size: 11px;
  font-weight: 500;
  color: var(--primary);
  line-height: 1.2;
}

.scroll-cue.end {
  color: var(--muted);
}

.tier-frame {
  position: relative;
  border: 1px solid var(--line);
  border-radius: 12px;
  overflow: hidden;
  background: var(--surface);
}

.tier-frame.has-more-right::after {
  content: '';
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  width: 14px;
  pointer-events: none;
  z-index: 4;
  box-shadow: inset -10px 0 10px -8px var(--overlay);
}

.tier-matrix-wrap {
  max-height: none;
  background: var(--surface);
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
}

.tier-matrix {
  width: 100%;
  min-width: 640px;
  table-layout: auto;
  border-collapse: separate;
  border-spacing: 0;
}

.tier-matrix.readonly {
  min-width: 390px;
}

.tier-matrix th,
.tier-matrix td {
  white-space: nowrap;
  padding: 12px 10px;
  vertical-align: middle;
}

.tier-matrix thead th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--surface-soft);
  border-bottom: 1px solid var(--line);
}

.tier-matrix tbody td {
  border-bottom: 1px solid var(--line-soft);
}

.tier-matrix:not(.readonly) tbody td {
  vertical-align: top;
}

.tier-matrix tbody tr:last-child td {
  border-bottom: 0;
}

.th-title {
  display: block;
}

.th-hint {
  display: block;
  margin-top: 2px;
  font-size: 11px;
  font-weight: 400;
  color: var(--muted);
}

.tier-matrix tr.disabled {
  opacity: 0.65;
}

.tier-matrix tr.current td {
  background: color-mix(in srgb, var(--primary) 12%, var(--surface));
}

.tier-matrix .col-name {
  width: 118px;
  min-width: 108px;
  text-align: left;
}

.tier-matrix.readonly .col-name {
  width: 92px;
  min-width: 84px;
}

.tier-matrix .col-num {
  width: 88px;
  text-align: center;
}

.tier-matrix.readonly .col-num {
  width: auto;
  min-width: 68px;
  text-align: center;
}

.tier-matrix .col-status {
  width: 84px;
  text-align: center;
}

.tier-matrix .col-actions {
  width: 96px;
  text-align: center;
}

.tier-matrix .sticky-col {
  position: sticky;
  left: 0;
  z-index: 2;
  background: var(--surface);
  box-shadow: 1px 0 0 var(--line);
}

.tier-matrix thead th.sticky-col {
  z-index: 3;
  background: var(--surface-soft);
}

.tier-matrix tbody tr:hover td.sticky-col {
  background: var(--surface-soft);
}

.tier-matrix tbody tr.current td.sticky-col {
  background: color-mix(in srgb, var(--primary) 12%, var(--surface));
}

.meta-line {
  display: block;
  margin-top: 4px;
  font-size: 11px;
  line-height: 1.3;
}

.pending-line {
  display: block;
  margin-top: 2px;
  font-size: 11px;
  line-height: 1.3;
  color: var(--primary);
}

.tier-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.tier-label strong {
  font-size: 14px;
  color: var(--text);
}

@media (max-width: 767px) {
  .tier-matrix th,
  .tier-matrix td {
    padding: 10px 8px;
  }

  .tier-matrix .col-name {
    width: 102px;
    min-width: 96px;
  }

  .tier-matrix.readonly .col-name {
    width: 82px;
    min-width: 76px;
  }

  .tier-label {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 3px;
  }

  .tier-label strong {
    font-size: 13px;
  }
}

.tier-tag {
  display: inline-flex;
  align-items: center;
  padding: 1px 6px;
  border-radius: 6px;
  font-size: 11px;
  font-weight: 600;
  color: var(--muted);
  background: var(--surface-soft);
  border: 1px solid var(--line);
}

.tier-readonly-name {
  display: grid;
  gap: 3px;
}

.tier-expiry {
  font-size: 11px;
  line-height: 1.3;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.tier-expiry.active {
  color: var(--primary);
}

.tier-tag.held {
  color: var(--primary);
  background: var(--primary-soft);
  border-color: var(--primary-border);
}

.tier-tag.current {
  color: var(--on-primary);
  background: var(--primary);
  border-color: var(--primary);
}

.num-cell,
.status-cell,
.actions-cell {
  text-align: center;
}

.num-cell {
  font-variant-numeric: tabular-nums;
}

.num-text {
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
}

.cell-input {
  display: block;
  box-sizing: border-box;
  width: 100%;
  height: 36px;
  min-height: 36px;
  padding: 6px 8px;
  line-height: 22px;
  border-radius: 8px;
  font-size: 13px;
}

.num-input {
  font-variant-numeric: tabular-nums;
  text-align: center;
  appearance: textfield;
  -moz-appearance: textfield;
}

.num-input::-webkit-outer-spin-button,
.num-input::-webkit-inner-spin-button {
  margin: 0;
  -webkit-appearance: none;
}

.toggle-badge {
  cursor: pointer;
  border: 0;
}

.status-control,
.row-actions {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 36px;
  gap: 10px;
  white-space: nowrap;
}

.row-actions .text-button:disabled {
  color: var(--muted);
  opacity: 0.55;
  cursor: not-allowed;
}

.tier-footnotes {
  margin: 0;
  padding: 0 0 0 16px;
  display: grid;
  gap: 4px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.5;
}

.tier-footnotes strong {
  color: var(--text);
  font-weight: 600;
}
</style>
