import { ref, computed, onBeforeUnmount } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { onBeforeRouteLeave } from 'vue-router'
import { useResource } from '@/shared/composables/useResource'
import { errorText } from '@/shared/lib/format'
import { accountApi } from '@/modules/douyin-account/adapters/api'
import { settingsApi } from '../adapters/api'
import { validateTimes, type MessageTimeFormat } from '../domain/settings'
import type { Account } from '@/modules/douyin-account/domain/types'
import type { DailyUsage } from '../domain/usage'
export function useSettings(uid: string, admin: boolean) {
  const account = ref<Account | null>(null),
    ownerAccount = ref(''),
    message = ref(''),
    messageTimeFormat = ref<MessageTimeFormat>('none'),
    times = ref<string[]>([]),
    baseline = ref(''),
    saving = ref(false),
    actionError = ref(''),
    enabled = ref(false),
    usage = ref<DailyUsage | null>(null)
  const draft = computed(() => ({
    message_text: message.value,
    include_real_time: messageTimeFormat.value !== 'none',
    message_time_format: messageTimeFormat.value,
    schedule_times: times.value,
  }))
  const dirty = computed(() => !!baseline.value && JSON.stringify(draft.value) !== baseline.value)
  useResource(
    async () => {
      if (admin || account.value?.credential.status !== 'checking') return null
      const found = (await accountApi.list()).accounts.find((a) => a.identity.uid === uid)
      if (found && account.value) account.value.credential = found.credential
      return null
    },
    null,
    4000,
  )
  const resource = useResource(async () => {
    const [settings, status, dailyUsage] = await Promise.all([
      settingsApi.get(uid, admin),
      settingsApi.status(),
      admin ? Promise.resolve(null) : settingsApi.usage(uid),
    ])
    if (admin) {
      const a = await accountApi.adminAccount(uid)
      account.value = a
      ownerAccount.value = a.owner_platform_account
    } else {
      account.value = (await accountApi.list()).accounts.find((a) => a.identity.uid === uid) || null
      if (!account.value) throw new Error('抖音号不存在或已解除绑定')
    }
    message.value = settings.message_text
    messageTimeFormat.value =
      settings.message_time_format || (settings.include_real_time ? 'full' : 'none')
    times.value = [...settings.schedule_times]
    baseline.value = JSON.stringify(draft.value)
    enabled.value = status.real_sending_enabled
    usage.value = dailyUsage
    return settings
  }, null)
  async function save() {
    const error = validateTimes(times.value)
    if (error) {
      actionError.value = error
      return false
    }
    saving.value = true
    actionError.value = ''
    try {
      await settingsApi.save(uid, draft.value, admin)
      baseline.value = JSON.stringify(draft.value)
      ElMessage.success('设置已保存')
      return true
    } catch (e) {
      actionError.value = errorText(e)
      return false
    } finally {
      saving.value = false
    }
  }
  async function automatic(value: boolean) {
    if (!account.value) return
    if (value && (dirty.value || !message.value.trim() || times.value.length === 0)) {
      actionError.value = '请先保存消息内容和发送时间，再开启自动发送'
      return
    }
    saving.value = true
    try {
      account.value = await settingsApi.automatic(uid, value, admin)
      ElMessage.success(value ? '自动发送已开启' : '自动发送已关闭，已排队任务继续执行')
    } catch (e) {
      actionError.value = errorText(e)
    } finally {
      saving.value = false
    }
  }
  const beforeUnload = (event: BeforeUnloadEvent) => {
    if (dirty.value) {
      event.preventDefault()
      event.returnValue = ''
    }
  }
  window.addEventListener('beforeunload', beforeUnload)
  onBeforeUnmount(() => window.removeEventListener('beforeunload', beforeUnload))
  onBeforeRouteLeave(async () => {
    if (!dirty.value) return true
    try {
      await ElMessageBox.confirm('当前修改尚未保存，仍然离开？', '离开设置', {
        confirmButtonText: '离开',
        cancelButtonText: '继续编辑',
      })
      return true
    } catch {
      return false
    }
  })
  return {
    ...resource,
    account,
    ownerAccount,
    message,
    messageTimeFormat,
    times,
    saving,
    actionError,
    enabled,
    usage,
    dirty,
    save,
    automatic,
  }
}
