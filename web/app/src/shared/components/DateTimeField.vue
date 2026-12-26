<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { createBodyScrollLock } from '@/shared/lib/bodyScrollLock'

const scrollLock = createBodyScrollLock()

type Wheel = 'year' | 'month' | 'day' | 'hour' | 'minute'

const props = withDefaults(
  defineProps<{
    modelValue: string
    label: string
    required?: boolean
    min?: string
    max?: string
  }>(),
  { required: false, min: '', max: '' },
)
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const pad = (value: number) => String(value).padStart(2, '0')
const currentYear = new Date().getFullYear()
const years = computed(() => {
  const selected = pendingYear.value || currentYear
  const first = Math.min(currentYear - 10, selected - 2)
  const last = Math.max(currentYear + 10, selected + 2)
  return Array.from({ length: last - first + 1 }, (_, index) => first + index)
})
const months = Array.from({ length: 12 }, (_, index) => index + 1)
const hours = Array.from({ length: 24 }, (_, index) => index)
const minutes = Array.from({ length: 60 }, (_, index) => index)
const days = computed(() =>
  Array.from(
    { length: new Date(pendingYear.value, pendingMonth.value, 0).getDate() },
    (_, index) => index + 1,
  ),
)
const open = ref(false)
const pendingYear = ref(currentYear)
const pendingMonth = ref(1)
const pendingDay = ref(1)
const pendingHour = ref(0)
const pendingMinute = ref(0)
const dialog = ref<HTMLElement | null>(null)
const yearWheel = ref<HTMLElement | null>(null)
const monthWheel = ref<HTMLElement | null>(null)
const dayWheel = ref<HTMLElement | null>(null)
const hourWheel = ref<HTMLElement | null>(null)
const minuteWheel = ref<HTMLElement | null>(null)
const itemHeight = 44

const pendingValue = computed(
  () =>
    `${pendingYear.value}-${pad(pendingMonth.value)}-${pad(pendingDay.value)}T${pad(pendingHour.value)}:${pad(pendingMinute.value)}`,
)
const invalid = computed(
  () =>
    (!!props.min && pendingValue.value < props.min) ||
    (!!props.max && pendingValue.value > props.max),
)
const displayValue = computed(() =>
  props.modelValue ? props.modelValue.replace('T', ' ') : '请选择日期和时间',
)

watch([pendingYear, pendingMonth], () => {
  if (pendingDay.value > days.value.length) pendingDay.value = days.value.length
})

function values(kind: Wheel) {
  if (kind === 'year') return years.value
  if (kind === 'month') return months
  if (kind === 'day') return days.value
  if (kind === 'hour') return hours
  return minutes
}

function selected(kind: Wheel) {
  if (kind === 'year') return pendingYear.value
  if (kind === 'month') return pendingMonth.value
  if (kind === 'day') return pendingDay.value
  if (kind === 'hour') return pendingHour.value
  return pendingMinute.value
}

function setSelected(kind: Wheel, value: number) {
  if (kind === 'year') pendingYear.value = value
  else if (kind === 'month') pendingMonth.value = value
  else if (kind === 'day') pendingDay.value = value
  else if (kind === 'hour') pendingHour.value = value
  else pendingMinute.value = value
}

function element(kind: Wheel) {
  if (kind === 'year') return yearWheel.value
  if (kind === 'month') return monthWheel.value
  if (kind === 'day') return dayWheel.value
  if (kind === 'hour') return hourWheel.value
  return minuteWheel.value
}

function scrollTo(kind: Wheel, value: number, behavior: ScrollBehavior = 'auto') {
  const index = Math.max(0, values(kind).indexOf(value))
  element(kind)?.scrollTo({ top: index * itemHeight, behavior })
}

async function show() {
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/.exec(props.modelValue)
  const initial = match
    ? [Number(match[1]), Number(match[2]), Number(match[3]), Number(match[4]), Number(match[5])]
    : (() => {
        const now = new Date()
        return [now.getFullYear(), now.getMonth() + 1, now.getDate(), now.getHours(), now.getMinutes()]
      })()
  ;[pendingYear.value, pendingMonth.value, pendingDay.value, pendingHour.value, pendingMinute.value] =
    initial
  open.value = true
  scrollLock.lock()
  await nextTick()
  for (const kind of ['year', 'month', 'day', 'hour', 'minute'] as Wheel[])
    scrollTo(kind, selected(kind))
  dialog.value?.focus()
}

function close() {
  open.value = false
  scrollLock.unlock()
}

function confirm() {
  if (invalid.value) return
  emit('update:modelValue', pendingValue.value)
  close()
}

function clear() {
  emit('update:modelValue', '')
  close()
}

function choose(kind: Wheel, value: number) {
  setSelected(kind, value)
  scrollTo(kind, value, 'smooth')
}

function onScroll(kind: Wheel, event: Event) {
  const list = values(kind)
  const index = Math.max(
    0,
    Math.min(list.length - 1, Math.round((event.currentTarget as HTMLElement).scrollTop / itemHeight)),
  )
  setSelected(kind, list[index])
}

onBeforeUnmount(() => scrollLock.unlock())
</script>

<template>
  <div class="field date-time-field">
    <span>{{ label }}</span>
    <button
      type="button"
      class="date-time-trigger"
      :class="{ placeholder: !modelValue }"
      :aria-label="label"
      :aria-required="required"
      @click="show"
    >
      <span>{{ displayValue }}</span><small>点击设置</small>
    </button>
  </div>
  <Teleport to="body">
    <Transition name="modal-fade">
      <div
        v-if="open"
        ref="dialog"
        class="date-time-overlay"
        role="dialog"
        aria-modal="true"
        :aria-label="`设置${label}`"
        tabindex="-1"
        @keydown.esc="close"
        @click.self="close"
      >
        <section class="date-time-dialog">
          <header>
            <div><h2>设置{{ label }}</h2><p>北京时间 · 精确到分钟</p></div>
            <strong aria-live="polite">{{ pendingValue.replace('T', ' ') }}</strong>
          </header>
          <div class="date-time-labels" aria-hidden="true">
            <span>年</span><span>月</span><span>日</span><span>时</span><span>分</span>
          </div>
          <div class="date-time-wheels">
            <div class="date-time-selection" aria-hidden="true" />
            <div
              v-for="kind in (['year', 'month', 'day', 'hour', 'minute'] as Wheel[])"
              :key="kind"
              :ref="(node) => {
                const target = node as HTMLElement | null
                if (kind === 'year') yearWheel = target
                else if (kind === 'month') monthWheel = target
                else if (kind === 'day') dayWheel = target
                else if (kind === 'hour') hourWheel = target
                else minuteWheel = target
              }"
              class="date-time-column"
              @scroll.passive="onScroll(kind, $event)"
            >
              <button
                v-for="value in values(kind)"
                :key="value"
                type="button"
                :class="{ selected: selected(kind) === value }"
                @click="choose(kind, value)"
              >
                {{ kind === 'year' ? value : pad(value) }}
              </button>
            </div>
          </div>
          <p v-if="invalid" class="date-time-error">
            {{ min && pendingValue < min ? `不能早于 ${min.replace('T', ' ')}` : `不能晚于 ${max.replace('T', ' ')}` }}
          </p>
          <footer>
            <button v-if="!required" type="button" class="text-button" @click="clear">清除</button>
            <span class="grow" />
            <button type="button" class="btn secondary" @click="close">取消</button>
            <button type="button" class="btn" :disabled="invalid" @click="confirm">确定</button>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.date-time-trigger {
  width: 100%;
  min-height: 44px;
  padding: 10px 13px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  border: 1px solid var(--line-strong);
  border-radius: 10px;
  color: var(--text);
  background: var(--input-bg);
  font-size: 16px;
  text-align: left;
}
.date-time-trigger.placeholder,
.date-time-trigger small {
  color: var(--muted);
}
.date-time-trigger small {
  font-size: 11px;
  white-space: nowrap;
}
.date-time-overlay {
  position: fixed;
  inset: 0;
  z-index: 2100;
  display: grid;
  place-items: center;
  padding: 18px;
  background: var(--overlay);
  overscroll-behavior: contain;
  touch-action: none;
}
.date-time-dialog {
  width: min(560px, 100%);
  padding: 22px;
  border: 1px solid var(--line);
  border-radius: 18px;
  color: var(--text);
  background: var(--surface-raised);
  box-shadow: var(--shadow-medium);
  overscroll-behavior: contain;
  touch-action: auto;
}
.date-time-dialog header,
.date-time-dialog footer {
  display: flex;
  align-items: center;
  gap: 12px;
}
.date-time-dialog header {
  justify-content: space-between;
  margin-bottom: 16px;
}
.date-time-dialog header p {
  margin-top: 4px;
  color: var(--muted);
  font-size: 12px;
}
.date-time-dialog header strong {
  font-variant-numeric: tabular-nums;
  color: var(--primary);
  font-size: 13px;
}
.date-time-labels,
.date-time-wheels {
  display: grid;
  grid-template-columns: 1.35fr repeat(4, 1fr);
  gap: 8px;
}
.date-time-labels {
  padding: 0 8px 8px;
  color: var(--muted);
  font-size: 11px;
  text-align: center;
}
.date-time-wheels {
  position: relative;
  height: 220px;
  overflow: hidden;
  border-block: 1px solid var(--line);
}
.date-time-selection {
  position: absolute;
  z-index: 0;
  left: 0;
  right: 0;
  top: 88px;
  height: 44px;
  border-block: 1px solid var(--primary-border);
  background: var(--primary-soft);
  pointer-events: none;
}
.date-time-column {
  position: relative;
  z-index: 1;
  overflow-y: auto;
  overscroll-behavior: contain;
  touch-action: pan-y;
  scroll-snap-type: y mandatory;
  scrollbar-width: none;
  padding-block: 88px;
}
.date-time-column::-webkit-scrollbar {
  display: none;
}
.date-time-column button {
  width: 100%;
  height: 44px;
  display: block;
  scroll-snap-align: center;
  border: 0;
  color: var(--muted);
  background: transparent;
  font-size: 15px;
  font-variant-numeric: tabular-nums;
}
.date-time-column button.selected {
  color: var(--text);
  font-weight: 700;
}
.date-time-error {
  margin-top: 10px;
  color: var(--danger-text);
  font-size: 12px;
}
.date-time-dialog footer {
  margin-top: 18px;
}
@media (max-width: 540px) {
  .date-time-overlay {
    align-items: end;
    padding: 0;
  }
  .date-time-dialog {
    width: 100%;
    padding: 20px 16px max(18px, env(safe-area-inset-bottom));
    border-radius: 20px 20px 0 0;
  }
  .date-time-dialog header {
    align-items: flex-start;
    flex-direction: column;
    gap: 6px;
  }
  .date-time-labels,
  .date-time-wheels {
    gap: 3px;
  }
  .date-time-column button {
    font-size: 14px;
  }
  .date-time-dialog footer .btn {
    padding-inline: 16px;
  }
}
</style>
