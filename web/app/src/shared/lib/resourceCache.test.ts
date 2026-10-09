import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  cachedResource,
  clearResourceCache,
  invalidateResourceCache,
  loadCachedResource,
  loadFreshCachedResource,
  resourceCacheSize,
} from './resourceCache'

describe('resourceCache', () => {
  beforeEach(() => {
    clearResourceCache()
    vi.useRealTimers()
  })

  it('deduplicates an in-flight request and stores its result', async () => {
    let resolve!: (value: { total: number }) => void
    const loader = vi.fn(
      () => new Promise<{ total: number }>((done) => (resolve = done)),
    )

    const first = loadCachedResource('runs:list', loader, 60_000)
    const second = loadCachedResource('runs:list', loader, 60_000)
    expect(loader).toHaveBeenCalledTimes(1)

    resolve({ total: 3 })
    await expect(first).resolves.toEqual({ total: 3 })
    await expect(second).resolves.toEqual({ total: 3 })
    expect(cachedResource<{ total: number }>('runs:list')?.data.total).toBe(3)
  })

  it('invalidates only matching cache namespaces', async () => {
    await loadCachedResource('accounts:list', async () => ['a'], 60_000)
    await loadCachedResource('accounts:usage', async () => ['b'], 60_000)
    await loadCachedResource('runs:list', async () => ['c'], 60_000)

    invalidateResourceCache('accounts:')

    expect(cachedResource('accounts:list')).toBeUndefined()
    expect(cachedResource('accounts:usage')).toBeUndefined()
    expect(cachedResource('runs:list')).toBeDefined()
    expect(resourceCacheSize()).toBe(1)
  })

  it('drops entries after their cache lifetime', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-10-09T00:00:00Z'))
    await loadCachedResource('subscription:status', async () => 'active', 1_000)
    expect(cachedResource('subscription:status')?.data).toBe('active')

    vi.advanceTimersByTime(1_001)
    expect(cachedResource('subscription:status')).toBeUndefined()
  })

  it('reuses fresh data for nested page requests', async () => {
    const loader = vi.fn(async () => ({ active: true }))
    await loadFreshCachedResource('subscription:status', loader, 30_000)
    await loadFreshCachedResource('subscription:status', loader, 30_000)

    expect(loader).toHaveBeenCalledTimes(1)
  })
})
