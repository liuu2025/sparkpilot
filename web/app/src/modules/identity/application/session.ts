import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { identityApi } from '../adapters/api'
import type { User } from '../domain/types'
import { clearResourceCache } from '@/shared/lib/resourceCache'
export const useSession = defineStore('session', () => {
  const user = ref<User | null>(null),
    ready = ref(false)
  const isAdmin = computed(() => user.value?.role === 'admin')
  const activityRefreshInterval = 12 * 60 * 60 * 1000
  let pending: Promise<void> | null = null,
    activityPending: Promise<void> | null = null,
    activityRefreshedAt = 0
  async function restore() {
    if (ready.value) return
    if (!pending)
      pending = identityApi
        .me()
        .then((value) => {
          user.value = value
          activityRefreshedAt = Date.now()
        })
        .catch(() => {
          user.value = null
          activityRefreshedAt = 0
        })
        .finally(() => {
          ready.value = true
          pending = null
        })
    await pending
  }
  async function refresh() {
    const nextUser = await identityApi.me()
    if (user.value?.id !== nextUser.id) clearResourceCache()
    user.value = nextUser
    ready.value = true
    activityRefreshedAt = Date.now()
  }
  async function touch() {
    const now = Date.now()
    if (
      !user.value ||
      activityPending ||
      now - activityRefreshedAt < activityRefreshInterval
    )
      return
    activityRefreshedAt = now
    activityPending = identityApi
      .me()
      .then((nextUser) => {
        if (user.value?.id !== nextUser.id) clearResourceCache()
        user.value = nextUser
      })
      .catch(() => {
        // Keep the current UI during a temporary network failure. A protected
        // request will still emit the normal session-expired event for 401s.
        activityRefreshedAt = 0
      })
      .finally(() => {
        activityPending = null
      })
    await activityPending
  }
  async function logout() {
    await identityApi.logout()
    clearResourceCache()
    user.value = null
    activityRefreshedAt = 0
  }
  function clear() {
    clearResourceCache()
    user.value = null
    ready.value = true
    activityRefreshedAt = 0
  }
  return { user, ready, isAdmin, restore, refresh, touch, logout, clear }
})
