type CacheEntry = {
  data?: unknown
  updatedAt: number
  expiresAt: number
  lastAccessedAt: number
  pending?: Promise<unknown>
}

const entries = new Map<string, CacheEntry>()
const MAX_ENTRIES = 100

function prune(now = Date.now()) {
  for (const [key, entry] of entries) {
    if (!entry.pending && entry.expiresAt <= now) entries.delete(key)
  }
  if (entries.size <= MAX_ENTRIES) return
  const removable = [...entries.entries()]
    .filter(([, entry]) => !entry.pending)
    .sort((a, b) => a[1].lastAccessedAt - b[1].lastAccessedAt)
  for (const [key] of removable.slice(0, entries.size - MAX_ENTRIES)) entries.delete(key)
}

export function cachedResource<T>(key: string) {
  if (!key) return undefined
  const now = Date.now()
  const entry = entries.get(key)
  if (!entry || entry.expiresAt <= now || entry.data === undefined) {
    if (entry && !entry.pending) entries.delete(key)
    return undefined
  }
  entry.lastAccessedAt = now
  return { data: entry.data as T, updatedAt: entry.updatedAt }
}

export function loadCachedResource<T>(
  key: string,
  loader: () => Promise<T>,
  cacheTime: number,
): Promise<T> {
  const existing = entries.get(key)
  if (existing?.pending) return existing.pending as Promise<T>

  const now = Date.now()
  const entry: CacheEntry = existing || {
    updatedAt: 0,
    expiresAt: now + cacheTime,
    lastAccessedAt: now,
  }
  const pending = loader()
    .then((data) => {
      const completedAt = Date.now()
      entry.data = data
      entry.updatedAt = completedAt
      entry.expiresAt = completedAt + cacheTime
      entry.lastAccessedAt = completedAt
      return data
    })
    .finally(() => {
      if (entry.pending === pending) entry.pending = undefined
      prune()
    })
  entry.pending = pending
  entry.expiresAt = Math.max(entry.expiresAt, now + cacheTime)
  entry.lastAccessedAt = now
  entries.set(key, entry)
  return pending
}

export function loadFreshCachedResource<T>(
  key: string,
  loader: () => Promise<T>,
  staleTime: number,
  cacheTime = 10 * 60 * 1000,
) {
  const cached = cachedResource<T>(key)
  if (cached && Date.now() - cached.updatedAt < staleTime) return Promise.resolve(cached.data)
  return loadCachedResource(key, loader, cacheTime)
}

export function invalidateResourceCache(prefix = '') {
  for (const key of entries.keys()) {
    if (!prefix || key === prefix || key.startsWith(prefix)) entries.delete(key)
  }
}

export function clearResourceCache() {
  entries.clear()
}

export function resourceCacheSize() {
  prune()
  return entries.size
}
