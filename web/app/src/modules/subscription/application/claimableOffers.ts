import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { useSession } from '@/modules/identity/application/session'
import { subscriptionApi } from '../adapters/api'
import type { Offer } from '../domain/types'

export const useClaimableOffers = defineStore('claimable-offers', () => {
  const count = ref(0)
  const ownerID = ref('')
  const hasClaimable = computed(() => count.value > 0)
  let pending: Promise<void> | null = null

  function reset() {
    count.value = 0
    ownerID.value = ''
  }

  function sync(offers: Offer[]) {
    const session = useSession()
    if (!session.user || session.isAdmin) {
      reset()
      return
    }
    ownerID.value = session.user.id
    count.value = offers.filter((offer) => !offer.claimed).length
  }

  async function refresh() {
    const session = useSession()
    const currentOwnerID = session.user?.id || ''
    if (!currentOwnerID || session.isAdmin) {
      reset()
      return
    }
    if (ownerID.value !== currentOwnerID) {
      ownerID.value = currentOwnerID
      count.value = 0
    }
    if (pending) return pending
    pending = subscriptionApi
      .offers()
      .then(({ offers }) => {
        const currentSession = useSession()
        if (currentSession.user?.id === currentOwnerID && !currentSession.isAdmin) sync(offers)
      })
      .catch(() => undefined)
      .finally(() => {
        pending = null
      })
    return pending
  }

  return { count, hasClaimable, refresh, sync, reset }
})
