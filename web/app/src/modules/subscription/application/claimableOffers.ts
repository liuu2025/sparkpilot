import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { useSession } from '@/modules/identity/application/session'
import { subscriptionApi } from '../adapters/api'
import type { Offer } from '../domain/types'

export const useClaimableOffers = defineStore('claimable-offers', () => {
  const count = ref(0)
  const offerItems = ref<Offer[]>([])
  const ownerID = ref('')
  const hasClaimable = computed(() => count.value > 0)
  let updatedAt = 0
  let pending: Promise<Offer[]> | null = null
  const STALE_TIME = 60_000

  function reset() {
    count.value = 0
    offerItems.value = []
    ownerID.value = ''
    updatedAt = 0
  }

  function sync(items: Offer[]) {
    const session = useSession()
    if (!session.user || session.isAdmin) {
      reset()
      return
    }
    ownerID.value = session.user.id
    offerItems.value = items
    count.value = items.filter((offer) => !offer.claimed).length
    updatedAt = Date.now()
  }

  function invalidate() {
    updatedAt = 0
  }

  async function refresh(force = false) {
    const session = useSession()
    const currentOwnerID = session.user?.id || ''
    if (!currentOwnerID || session.isAdmin) {
      reset()
      return []
    }
    if (ownerID.value !== currentOwnerID) {
      ownerID.value = currentOwnerID
      count.value = 0
      offerItems.value = []
      updatedAt = 0
    }
    if (!force && updatedAt && Date.now() - updatedAt < STALE_TIME) return offerItems.value
    if (pending) return pending
    pending = subscriptionApi
      .offers()
      .then(({ offers }) => {
        const currentSession = useSession()
        if (currentSession.user?.id === currentOwnerID && !currentSession.isAdmin) sync(offers)
        return offers
      })
      .catch(() => offerItems.value)
      .finally(() => {
        pending = null
      })
    return pending
  }

  return { count, offers: offerItems, hasClaimable, refresh, sync, invalidate, reset }
})
