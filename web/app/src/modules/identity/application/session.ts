import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { identityApi } from '../adapters/api'
import type { User } from '../domain/types'
import { clearResourceCache } from '@/shared/lib/resourceCache'
export const useSession = defineStore('session', () => {
  const user = ref<User | null>(null),
    ready = ref(false)
  const isAdmin = computed(() => user.value?.role === 'admin')
  let pending: Promise<void> | null = null
  async function restore() {
    if (ready.value) return
    if (!pending)
      pending = identityApi
        .me()
        .then((value) => {
          user.value = value
        })
        .catch(() => {
          user.value = null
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
  }
  async function logout() {
    await identityApi.logout()
    clearResourceCache()
    user.value = null
  }
  function clear() {
    clearResourceCache()
    user.value = null
    ready.value = true
  }
  return { user, ready, isAdmin, restore, refresh, logout, clear }
})
