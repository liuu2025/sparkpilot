import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { useSession } from '@/modules/identity/application/session'
import { supportApi, type SupportUpdates } from '../adapters/api'

export const useSupportUpdates = defineStore('support-updates', () => {
  const session = useSession()
  const owner = ref(''), unread = ref(false)
  const ownerKey = () => session.user ? `${session.user.id}:${session.user.lifecycle_no}` : ''
  const hasUnread = computed(() => Boolean(ownerKey()) && owner.value === ownerKey() && unread.value)
  let refreshedAt = 0
  let issued = 0, applied = 0, currentRevision = 0, seenRevision = 0
  let pending: { owner: string; promise: Promise<void> } | undefined
  function selectOwner(forOwner: string) {
    if (owner.value === forOwner) return
    owner.value = forOwner; unread.value = false; refreshedAt = 0
    applied = 0; currentRevision = 0; seenRevision = 0
  }
  function sync(value: SupportUpdates, forOwner: string, sequence: number) {
    if (ownerKey() !== forOwner) return
    if (!Number.isSafeInteger(value.revision) || !Number.isSafeInteger(value.seen_revision)) return
    selectOwner(forOwner)
    seenRevision = Math.max(seenRevision, value.seen_revision)
    if (sequence >= applied) { applied = sequence; currentRevision = value.revision }
    unread.value = currentRevision > seenRevision
    refreshedAt = Date.now()
  }
  async function refresh(force = false) {
    const requestedOwner = ownerKey()
    if (!requestedOwner) { owner.value = ''; unread.value = false; refreshedAt = 0; return }
    selectOwner(requestedOwner)
    if (!force && Date.now() - refreshedAt < 60_000) return
    if (pending?.owner === requestedOwner) return pending.promise
    const sequence = ++issued
    const request = supportApi.updates().then(value => sync(value, requestedOwner, sequence)).catch(() => {
      // Keep the last known indicator during a temporary network failure.
    }).finally(() => { if (pending?.promise === request) pending = undefined })
    pending = { owner: requestedOwner, promise: request }
    return request
  }
  async function markRead(revision: number, forOwner: string) {
    if (!forOwner || ownerKey() !== forOwner) return
    // The server returns the latest unread status. A newer publication remains unread.
    const sequence = ++issued
    const value = await supportApi.read(revision)
    sync(value, forOwner, sequence)
  }
  return { hasUnread, refresh, markRead, ownerKey }
})
