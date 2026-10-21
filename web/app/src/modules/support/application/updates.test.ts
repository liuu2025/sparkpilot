import { beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { useSupportUpdates } from './updates'

const api = vi.hoisted(() => ({ updates: vi.fn(), read: vi.fn() }))
const session = reactive<{ user: { id: string; lifecycle_no: number } | null }>({ user: null })
vi.mock('@/modules/identity/application/session', () => ({ useSession: () => session }))
vi.mock('../adapters/api', () => ({ supportApi: api }))

beforeEach(() => {
  setActivePinia(createPinia())
  session.user = { id: 'user', lifecycle_no: 1 }
  api.updates.mockReset(); api.read.mockReset()
})

describe('help update indicators', () => {
  it('clears only after acknowledgement and caches metadata', async () => {
    api.updates.mockResolvedValue({ revision: 2, seen_revision: 0, unread: true })
    api.read.mockResolvedValue({ revision: 2, seen_revision: 2, unread: false })
    const store = useSupportUpdates()
    await store.refresh()
    expect(store.hasUnread).toBe(true)
    await store.markRead(2, store.ownerKey())
    expect(store.hasUnread).toBe(false)
    await store.refresh()
    expect(api.updates).toHaveBeenCalledTimes(1)
  })
  it('retains an update published after the displayed snapshot', async () => {
    api.read.mockResolvedValue({ revision: 3, seen_revision: 2, unread: true })
    const store = useSupportUpdates()
    await store.markRead(2, store.ownerKey())
    expect(store.hasUnread).toBe(true)
  })
  it('does not let a delayed metadata request undo a read acknowledgement', async () => {
    let resolve!: (value: object) => void
    api.updates.mockImplementation(() => new Promise(r => { resolve = r }))
    api.read.mockResolvedValue({ revision: 2, seen_revision: 2, unread: false })
    const store = useSupportUpdates()
    const pending = store.refresh()
    await store.markRead(2, store.ownerKey())
    resolve({ revision: 2, seen_revision: 0, unread: true })
    await pending
    expect(store.hasUnread).toBe(false)
  })
  it('isolates users and registration lifecycles during overlapping requests', async () => {
    let resolve!: (value: object) => void
    api.updates.mockImplementationOnce(() => new Promise(r => { resolve = r }))
    const store = useSupportUpdates()
    const old = store.refresh()
    session.user = { id: 'user', lifecycle_no: 2 }
    api.updates.mockResolvedValue({ revision: 2, seen_revision: 2, unread: false })
    await store.refresh()
    resolve({ revision: 3, seen_revision: 0, unread: true })
    await old
    expect(store.hasUnread).toBe(false)
    await store.markRead(3, 'user:1')
    expect(api.read).not.toHaveBeenCalled()
  })
})
