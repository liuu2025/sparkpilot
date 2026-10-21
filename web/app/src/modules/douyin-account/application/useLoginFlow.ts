import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { accountApi } from '../adapters/api'
import type { LoginSession } from '../domain/types'
import { errorText } from '@/shared/lib/format'
import { invalidateResourceCache } from '@/shared/lib/resourceCache'

const terminalStatuses = ['logged_in', 'failed', 'cancelled', 'expired']

function accessibleRemoteURL(raw: string | undefined) {
  if (!raw) return ''
  try {
    const url = new URL(raw, window.location.origin)
    const loopback = ['127.0.0.1', 'localhost', '::1'].includes(url.hostname)
    if (loopback && !['127.0.0.1', 'localhost', '::1'].includes(window.location.hostname)) {
      url.hostname = window.location.hostname
    }
    return url.toString()
  } catch {
    return raw
  }
}

export function useLoginFlow(expectedUID = '') {
  const session = ref<LoginSession | null>(null)
  const error = ref('')
  const busy = ref(false)
  const mobileLink = ref('')
  const fallbackMobileLink = ref('')
  const linkUnavailable = ref(false)
  const launchAttempted = ref(false)
  const now = ref(Date.now())
  let stopped = false
  let timer: ReturnType<typeof setTimeout> | undefined
  const clock = window.setInterval(() => (now.value = Date.now()), 1000)

  const terminal = computed(
    () => !!session.value && terminalStatuses.includes(session.value.status),
  )
  const remainingSeconds = computed(() => {
    if (!session.value?.expires_at || terminal.value) return null
    return Math.max(0, Math.ceil((new Date(session.value.expires_at).getTime() - now.value) / 1000))
  })
  const remoteURL = computed(() => accessibleRemoteURL(session.value?.remote_url))
  const qr = computed(() =>
    session.value?.status === 'waiting_qr' && session.value.qr_version
      ? '/api/v1/douyin/login-sessions/' +
        encodeURIComponent(session.value.id) +
        '/qr?v=' +
        encodeURIComponent(session.value.qr_version || '')
      : '',
  )
  const titles: Record<string, string> = {
    starting: '正在准备独立登录环境',
    waiting_qr: '使用抖音扫码登录',
    waiting_verification: '请完成身份验证',
    waiting_sms: '输入手机验证码',
    identifying: '正在识别账号',
    verifying_storage: '登录成功，正在保存登录状态',
    logged_in: '抖音号已添加',
    failed: '登录未完成',
    cancelled: '本次登录已取消',
    expired: '本次登录已超时',
  }
  const title = computed(() => titles[session.value?.status || ''] || '添加你的抖音号')

  function schedulePoll() {
    clearTimeout(timer)
    if (!stopped && session.value && !terminal.value) timer = setTimeout(poll, 1500)
  }
  async function poll() {
    if (stopped || !session.value || terminal.value) return
    try {
      const previousQR = session.value.qr_version
      const result = await accountApi.status(session.value.id)
      if (stopped) return
      session.value = result
      if (result.status === 'logged_in') invalidateResourceCache('accounts:')
      if (previousQR !== result.qr_version) {
        mobileLink.value = ''
        fallbackMobileLink.value = ''
        linkUnavailable.value = false
        launchAttempted.value = false
      }
      error.value = ''
    } catch (e) {
      if (!stopped) error.value = errorText(e)
    }
    schedulePoll()
  }
  async function resume() {
    try {
      const result = await accountApi.current()
      if (!stopped && result.session) {
        if ((result.session.expected_uid ?? '') !== expectedUID) {
          error.value = '已有其他登录流程，请先完成或取消该流程后再重新登录。'
          return
        }
        session.value = result.session
        schedulePoll()
      }
    } catch {
      // The add page remains usable when no previous in-memory session can be restored.
    }
  }
  async function start() {
    if (busy.value) return
    busy.value = true
    error.value = ''
    mobileLink.value = ''
    fallbackMobileLink.value = ''
    linkUnavailable.value = false
    launchAttempted.value = false
    try {
      session.value = await accountApi.start(expectedUID)
      schedulePoll()
    } catch (e) {
      error.value = errorText(e)
    } finally {
      busy.value = false
    }
  }
  async function action(kind: string, code = '') {
    if (!session.value || busy.value) return
    busy.value = true
    error.value = ''
    let actionFailure: unknown
    try {
      await accountApi.action(session.value.id, kind, code)
    } catch (e) {
      actionFailure = e
    }
    try {
      session.value = await accountApi.status(session.value.id)
      if (terminalStatuses.includes(session.value.status)) {
        if (session.value.status === 'logged_in') invalidateResourceCache('accounts:')
        error.value = ''
        return
      }
      if (actionFailure) error.value = errorText(actionFailure)
      schedulePoll()
    } catch (e) {
      error.value = errorText(actionFailure || e)
    } finally {
      busy.value = false
    }
  }
  async function getLink() {
    if (!session.value) return
    busy.value = true
    error.value = ''
    try {
      const result = await accountApi.link(session.value.id)
      if (result.can_launch_app && result.app_launch_url) {
        mobileLink.value = result.app_launch_url
        fallbackMobileLink.value = result.app_launch_fallback_url || ''
        linkUnavailable.value = false
        launchAttempted.value = false
      } else {
        mobileLink.value = ''
        fallbackMobileLink.value = ''
        linkUnavailable.value = true
      }
    } catch (e) {
      error.value = errorText(e)
    } finally {
      busy.value = false
    }
  }
  async function cancel() {
    if (session.value && !terminal.value) await action('cancel')
  }

  function markLaunchAttempted() {
    launchAttempted.value = true
  }

  onMounted(resume)
  onBeforeUnmount(() => {
    stopped = true
    clearTimeout(timer)
    window.clearInterval(clock)
  })
  return {
    session,
    error,
    busy,
    terminal,
    qr,
    title,
    mobileLink,
    fallbackMobileLink,
    linkUnavailable,
    launchAttempted,
    remoteURL,
    remainingSeconds,
    start,
    action,
    getLink,
    cancel,
    markLaunchAttempted,
  }
}
