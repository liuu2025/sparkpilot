import { onBeforeUnmount, onMounted, ref, toValue, watch, type MaybeRefOrGetter } from 'vue'

interface IdleAttentionOptions {
  idleMs?: number
  repeatMs?: number
  pulseMs?: number
  maxPulses?: number
}

export function useIdleAttention(
  enabled: MaybeRefOrGetter<boolean>,
  options: IdleAttentionOptions = {},
) {
  const active = ref(false)
  const idleMs = options.idleMs ?? 3500
  const repeatMs = options.repeatMs ?? 6500
  const pulseMs = options.pulseMs ?? 1400
  const maxPulses = options.maxPulses ?? 3
  let mounted = false
  let pulseCount = 0
  let idleTimer: number | undefined
  let pulseTimer: number | undefined

  function clearTimers() {
    window.clearTimeout(idleTimer)
    window.clearTimeout(pulseTimer)
    idleTimer = undefined
    pulseTimer = undefined
    active.value = false
  }

  function schedule(delay = idleMs) {
    clearTimers()
    if (!mounted || !toValue(enabled) || document.hidden || pulseCount >= maxPulses) return
    idleTimer = window.setTimeout(() => {
      if (!toValue(enabled) || document.hidden) return
      active.value = true
      pulseCount += 1
      pulseTimer = window.setTimeout(() => {
        active.value = false
        schedule(repeatMs)
      }, pulseMs)
    }, delay)
  }

  function reset() {
    pulseCount = 0
    schedule()
  }

  function onVisibilityChange() {
    if (document.hidden) clearTimers()
    else reset()
  }

  const stopWatching = watch(
    () => toValue(enabled),
    () => {
      pulseCount = 0
      schedule()
    },
  )

  onMounted(() => {
    mounted = true
    const events: Array<keyof DocumentEventMap> = ['pointerdown', 'keydown', 'input', 'scroll']
    for (const event of events)
      document.addEventListener(event, reset, { passive: true, capture: true })
    document.addEventListener('visibilitychange', onVisibilityChange)
    schedule()
  })

  onBeforeUnmount(() => {
    mounted = false
    clearTimers()
    stopWatching()
    const events: Array<keyof DocumentEventMap> = ['pointerdown', 'keydown', 'input', 'scroll']
    for (const event of events) document.removeEventListener(event, reset, true)
    document.removeEventListener('visibilitychange', onVisibilityChange)
  })

  return active
}
