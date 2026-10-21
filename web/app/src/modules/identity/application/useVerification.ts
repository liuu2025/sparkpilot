import { ref, computed, onBeforeUnmount, onMounted } from 'vue'
import { identityApi } from '../adapters/api'
import type { Attempt } from '../domain/types'
import { errorText } from '@/shared/lib/format'
import { copyText } from '@/shared/lib/clipboard'
export function useVerification(purpose: string, completed: () => Promise<void>) {
  const attempt = ref<Attempt | null>(null),
    busy = ref(false),
    restoring = ref(false),
    error = ref(''),
    copied = ref(false),
    now = ref(Date.now())
  let stopped = false,
    timer: ReturnType<typeof setTimeout> | undefined,
    copyTimer: ReturnType<typeof setTimeout> | undefined
  const clock = setInterval(() => (now.value = Date.now()), 1000)
  const storageKey = `sparkpilot:wechat-verification:${purpose}`
  const remaining = computed(() =>
    attempt.value
      ? Math.max(0, Math.ceil((new Date(attempt.value.expires_at).getTime() - now.value) / 1000))
      : 0,
  )
  function remember(id: string) {
    try {
      sessionStorage.setItem(storageKey, id)
    } catch {
      // Private browsing may disable storage; the active page can still finish normally.
    }
  }
  function forget() {
    try {
      sessionStorage.removeItem(storageKey)
    } catch {
      // Nothing else is required when browser storage is unavailable.
    }
  }
  function remembered(): string {
    try {
      return sessionStorage.getItem(storageKey) || ''
    } catch {
      return ''
    }
  }
  async function accept(result: Attempt): Promise<boolean> {
    attempt.value = result
    error.value = ''
    if (['verified', 'cancelled'].includes(result.status)) {
      forget()
      await completed()
      return false
    }
    if (result.status === 'expired') {
      forget()
      return false
    }
    remember(result.id)
    return result.status === 'pending'
  }
  function schedulePoll() {
    clearTimeout(timer)
    if (!stopped && attempt.value?.status === 'pending') {
      timer = setTimeout(poll, attempt.value.poll_after_ms || 1500)
    }
  }
  async function poll() {
    if (stopped || !attempt.value) return
    let shouldContinue = false
    try {
      const result = await identityApi.check(attempt.value.id)
      if (stopped) return
      shouldContinue = await accept(result)
    } catch (e) {
      if (!stopped) {
        error.value = errorText(e)
        if (error.value.includes('不存在或已过期') || error.value.includes('不属于当前浏览器')) {
          forget()
        } else {
          timer = setTimeout(poll, Math.max(3000, attempt.value?.poll_after_ms || 0))
        }
      }
    }
    if (shouldContinue) schedulePoll()
  }
  async function start() {
    if (busy.value || restoring.value) return
    clearTimeout(timer)
    busy.value = true
    error.value = ''
    copied.value = false
    try {
      const result = await identityApi.start(purpose)
      if (!stopped) {
        if (await accept(result)) schedulePoll()
      }
    } catch (e) {
      if (!stopped) error.value = errorText(e)
    } finally {
      busy.value = false
    }
  }
  async function restore() {
    const id = remembered()
    if (!id || stopped) return
    restoring.value = true
    try {
      const result = await identityApi.check(id)
      if (!stopped && (await accept(result))) schedulePoll()
    } catch (e) {
      if (!stopped) {
        const message = errorText(e)
        error.value = message
        if (message.includes('不存在或已过期') || message.includes('不属于当前浏览器')) {
          forget()
        } else {
          timer = setTimeout(restore, 3000)
        }
      }
    } finally {
      restoring.value = false
    }
  }
  async function copy() {
    if (await copyText(attempt.value?.code || '')) {
      error.value = ''
      copied.value = true
      clearTimeout(copyTimer)
      copyTimer = setTimeout(() => (copied.value = false), 2000)
    } else {
      copied.value = false
      error.value = '自动复制失败，请长按上方验证码复制'
    }
  }
  function discard() {
    clearTimeout(timer)
    forget()
    attempt.value = null
    copied.value = false
  }
  onBeforeUnmount(() => {
    stopped = true
    clearTimeout(timer)
    clearTimeout(copyTimer)
    clearInterval(clock)
  })
  onMounted(restore)
  return { attempt, busy, restoring, error, copied, remaining, start, copy, discard }
}
