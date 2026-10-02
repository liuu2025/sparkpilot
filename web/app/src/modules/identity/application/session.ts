import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { identityApi } from '../adapters/api'
import type { User } from '../domain/types'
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
    user.value = await identityApi.me()
    ready.value = true
  }
  async function logout() {
    await identityApi.logout()
    user.value = null
  }
  function clear() {
    user.value = null
    ready.value = true
  }
  return { user, ready, isAdmin, restore, refresh, logout, clear }
})
