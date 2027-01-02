import { ref, computed, onBeforeUnmount, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { onBeforeRouteLeave } from 'vue-router'
import { useResource } from '@/shared/composables/useResource'
import { errorText } from '@/shared/lib/format'
import { accountApi } from '@/modules/douyin-account/adapters/api'
import { settingsApi } from '../adapters/api'
import { validateMessage, validateTimes, type MessageTimeFormat } from '../domain/settings'
import type { Account } from '@/modules/douyin-account/domain/types'
import type { DailyUsage } from '../domain/usage'
import { invalidateResourceCache, loadFreshCachedResource } from '@/shared/lib/resourceCache'
export function useSettings(uid: string, admin: boolean) {
  const account = ref<Account | null>(null),
    ownerAccount = ref(''),
    message = ref(''),
    messageTimeFormat = ref<MessageTimeFormat>('none'),
    defaultContentType = ref<'text' | 'emoji'>('text'),
    defaultEmojiName = ref(''),
    times = ref<string[]>([]),
    savedMessage = ref(''),
    savedMessageTimeFormat = ref<MessageTimeFormat>('none'),
    savedDefaultContentType = ref<'text' | 'emoji'>('text'),
    savedDefaultEmojiName = ref(''),
    savedTimes = ref<string[]>([]),
    loaded = ref(false),
    saving = ref(false),
    actionError = ref(''),
    enabled = ref(false),
    usage = ref<DailyUsage | null>(null)
  const messageDirty = computed(
    () =>
      loaded.value &&
      (message.value !== savedMessage.value ||
        messageTimeFormat.value !== savedMessageTimeFormat.value ||
        defaultContentType.value !== savedDefaultContentType.value ||
        defaultEmojiName.value !== savedDefaultEmojiName.value),
  )
  const timesDirty = computed(
    () => loaded.value && JSON.stringify(times.value) !== JSON.stringify(savedTimes.value),
  )
  const dirty = computed(() => messageDirty.value || timesDirty.value)
  let maintenanceRefreshedAt = 0
  useResource(
    async () => {
      if (!account.value || (account.value.credential.status !== 'checking' && Date.now() - maintenanceRefreshedAt < 60_000)) return null
      const found = admin ? await accountApi.adminAccount(uid) : (await accountApi.list()).accounts.find((a) => a.identity.uid === uid)
      if (found && account.value) { account.value.credential = found.credential; account.value.login_maintenance = found.login_maintenance; maintenanceRefreshedAt = Date.now() }
      return null
    },
    null,
    4000,
  )
  const resource = useResource(async () => {
    const [settings, status, dailyUsage, selectedAccount] = await Promise.all([
      settingsApi.get(uid, admin),
      loadFreshCachedResource('settings:global-status', settingsApi.status, 30_000),
      admin ? Promise.resolve(null) : settingsApi.usage(uid),
      admin
        ? accountApi.adminAccount(uid)
        : loadFreshCachedResource('accounts:list', accountApi.list, 15_000).then(
            (page) => page.accounts.find((a) => a.identity.uid === uid) || null,
          ),
    ])
    if (!selectedAccount) throw new Error('抖音号不存在或已解除绑定')
    return { settings, status, dailyUsage, selectedAccount }
  }, null, 0, undefined, {
    key: `settings:${admin ? 'admin' : 'user'}:${uid}`,
    staleTime: 30_000,
  })
  watch(
    () => resource.data.value,
    (value) => {
      if (!value || loaded.value) return
      const { settings, status, dailyUsage, selectedAccount } = value
      account.value = selectedAccount
      if (admin && 'owner_platform_account' in selectedAccount)
        ownerAccount.value = String(selectedAccount.owner_platform_account)
      message.value = settings.message_text
      messageTimeFormat.value =
        settings.message_time_format || (settings.include_real_time ? 'full' : 'none')
      defaultContentType.value = settings.default_content_type === 'emoji' ? 'emoji' : 'text'
      defaultEmojiName.value = settings.default_emoji_name || ''
      times.value = [...settings.schedule_times]
      savedMessage.value = message.value
      savedMessageTimeFormat.value = messageTimeFormat.value
      savedDefaultContentType.value = defaultContentType.value
      savedDefaultEmojiName.value = defaultEmojiName.value
      savedTimes.value = [...times.value]
      loaded.value = true
      enabled.value = status.real_sending_enabled
      usage.value = dailyUsage
    },
    { immediate: true },
  )
  function validateCurrentDefaultContent() {
    if (defaultContentType.value === 'emoji') {
      return defaultEmojiName.value.trim() ? '' : '请选择一个可用的官方表情'
    }
    return validateMessage(message.value)
  }
  async function saveMessage() {
    const error = validateCurrentDefaultContent()
    if (error) {
      actionError.value = error
      return false
    }
    saving.value = true
    actionError.value = ''
    try {
      await settingsApi.save(
        uid,
        {
          message_text: message.value,
          include_real_time: messageTimeFormat.value !== 'none',
          message_time_format: messageTimeFormat.value,
          default_content_type: defaultContentType.value,
          default_emoji_name: defaultEmojiName.value,
          schedule_times: savedTimes.value,
        },
        admin,
      )
      savedMessage.value = message.value
      savedMessageTimeFormat.value = messageTimeFormat.value
      savedDefaultContentType.value = defaultContentType.value
      savedDefaultEmojiName.value = defaultEmojiName.value
      invalidateResourceCache(`settings:${admin ? 'admin' : 'user'}:${uid}`)
      invalidateResourceCache('accounts:')
      ElMessage.success('默认发送内容已保存')
      return true
    } catch (e) {
      actionError.value = errorText(e)
      return false
    } finally {
      saving.value = false
    }
  }
  async function saveTimes() {
    const savedValid =
      savedDefaultContentType.value === 'emoji'
        ? savedDefaultEmojiName.value.trim() !== ''
        : !validateMessage(savedMessage.value)
    const error = (!savedValid ? '请先保存默认发送内容' : '') || validateTimes(times.value)
    if (error) {
      actionError.value = error
      return false
    }
    saving.value = true
    actionError.value = ''
    try {
      await settingsApi.save(
        uid,
        {
          message_text: savedMessage.value,
          include_real_time: savedMessageTimeFormat.value !== 'none',
          message_time_format: savedMessageTimeFormat.value,
          default_content_type: savedDefaultContentType.value,
          default_emoji_name: savedDefaultEmojiName.value,
          schedule_times: times.value,
        },
        admin,
      )
      savedTimes.value = [...times.value]
      invalidateResourceCache(`settings:${admin ? 'admin' : 'user'}:${uid}`)
      invalidateResourceCache('accounts:')
      ElMessage.success('发送时间已保存')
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
    if (value) {
      const messageError = validateCurrentDefaultContent()
      if (messageError) {
        actionError.value = messageError
        return
      }
      if (times.value.length === 0) {
        actionError.value = '请至少设置一个发送时间，再开启自动发送'
        return
      }
      if (messageDirty.value) {
        actionError.value = '请先保存消息内容，再开启自动发送'
        return
      }
      if (timesDirty.value) {
        actionError.value = '请先保存发送时间，再开启自动发送'
        return
      }
    }
    saving.value = true
    try {
      account.value = await settingsApi.automatic(uid, value, admin)
      invalidateResourceCache(`settings:${admin ? 'admin' : 'user'}:${uid}`)
      invalidateResourceCache('accounts:')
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
    defaultContentType,
    defaultEmojiName,
    times,
    saving,
    actionError,
    enabled,
    usage,
    dirty,
    messageDirty,
    timesDirty,
    saveMessage,
    saveTimes,
    automatic,
  }
}
