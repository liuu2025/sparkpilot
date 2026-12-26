<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref } from 'vue'
import { createBodyScrollLock } from '@/shared/lib/bodyScrollLock'

const scrollLock = createBodyScrollLock()

const props = defineProps<{ modelValue: string; label: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const hours = Array.from({ length: 24 }, (_, index) => index)
const minutes = Array.from({ length: 60 }, (_, index) => index)
const open = ref(false)
const pendingHour = ref(8)
const pendingMinute = ref(0)
const hourWheel = ref<HTMLElement | null>(null)
const minuteWheel = ref<HTMLElement | null>(null)
const dialog = ref<HTMLElement | null>(null)
const itemHeight = 48

const pad = (value: number) => String(value).padStart(2, '0')

function scrollToValue(
  element: HTMLElement | null,
  value: number,
  behavior: ScrollBehavior = 'auto',
) {
  element?.scrollTo({ top: value * itemHeight, behavior })
}

async function show() {
  const match = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(props.modelValue)
  const now = new Date()
  pendingHour.value = match ? Number(match[1]) : now.getHours()
  pendingMinute.value = match ? Number(match[2]) : now.getMinutes()
  open.value = true
  scrollLock.lock()
  await nextTick()
  scrollToValue(hourWheel.value, pendingHour.value)
  scrollToValue(minuteWheel.value, pendingMinute.value)
  dialog.value?.focus()
}

function close() {
  open.value = false
  scrollLock.unlock()
}

function confirm() {
  emit('update:modelValue', `${pad(pendingHour.value)}:${pad(pendingMinute.value)}`)
  close()
}

function choose(kind: 'hour' | 'minute', value: number) {
  if (kind === 'hour') {
    pendingHour.value = value
    scrollToValue(hourWheel.value, value)
  } else {
    pendingMinute.value = value
    scrollToValue(minuteWheel.value, value)
  }
}

function onScroll(kind: 'hour' | 'minute', event: Event) {
  const element = event.currentTarget as HTMLElement
  const maximum = kind === 'hour' ? 23 : 59
  const value = Math.max(0, Math.min(maximum, Math.round(element.scrollTop / itemHeight)))
  if (kind === 'hour') pendingHour.value = value
  else pendingMinute.value = value
}

onBeforeUnmount(() => scrollLock.unlock())
</script>

<template>
  <button type="button" class="time-picker-trigger" :aria-label="label" @click="show">
    <span>{{ modelValue || '--:--' }}</span
    ><small>点击设置</small>
  </button>
  <Teleport to="body">
    <Transition name="modal-fade">
      <div
        v-if="open"
        ref="dialog"
        class="time-wheel-overlay"
        role="dialog"
        aria-modal="true"
        :aria-label="label"
        tabindex="-1"
        @keydown.esc="close"
        @click.self="close"
      >
        <section class="time-wheel-dialog">
          <header>
            <div>
              <h2>设置{{ label }}</h2>
              <p>24小时制 · 北京时间 · 精确到分钟</p>
            </div>
            <strong aria-live="polite">{{ pad(pendingHour) }}:{{ pad(pendingMinute) }}</strong>
          </header>
          <div class="time-wheel-labels" aria-hidden="true"><span>时</span><span>分</span></div>
          <div class="time-wheel-body">
            <div class="time-wheel-selection" aria-hidden="true" />
            <div
              ref="hourWheel"
              class="time-wheel-column"
              aria-label="小时"
              @scroll.passive="onScroll('hour', $event)"
            >
              <button
                v-for="hour in hours"
                :key="hour"
                type="button"
                :class="{ selected: pendingHour === hour }"
                @click="choose('hour', hour)"
              >
                {{ pad(hour) }}
              </button>
            </div>
            <div
              ref="minuteWheel"
              class="time-wheel-column"
              aria-label="分钟"
              @scroll.passive="onScroll('minute', $event)"
            >
              <button
                v-for="minute in minutes"
                :key="minute"
                type="button"
                :class="{ selected: pendingMinute === minute }"
                @click="choose('minute', minute)"
              >
                {{ pad(minute) }}
              </button>
            </div>
          </div>
          <footer>
            <button type="button" class="btn secondary" @click="close">取消</button>
            <button type="button" class="btn" @click="confirm">确认时间</button>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
