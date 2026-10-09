import { onMounted, onBeforeUnmount, shallowRef, ref, nextTick } from 'vue'
import { restorePosition } from '../lib/scroll'
import { errorText } from '../lib/format'
import { cachedResource, loadCachedResource } from '../lib/resourceCache'

type ResourceOptions = {
  key?: string | (() => string)
  staleTime?: number
  cacheTime?: number
  immediate?: boolean
}

export function useResource<T>(
  fetcher: () => Promise<T>,
  initial: T,
  interval = 0,
  shouldPoll: (value: T) => boolean = () => true,
  options: ResourceOptions = {},
) {
  const resolveKey = () =>
    typeof options.key === 'function' ? options.key() : options.key || ''
  const initialCache = cachedResource<T>(resolveKey())
  const data = shallowRef<T>(initialCache?.data ?? initial),
    error = ref(''),
    loading = ref(options.immediate !== false && !initialCache),
    refreshing = ref(false)
  let generation = 0,
    stopped = false,
    hasResolved = Boolean(initialCache),
    activeKey = resolveKey(),
    timer: ReturnType<typeof setTimeout> | undefined

  async function load(quiet = false, force = true) {
    const id = ++generation
    const cacheKey = resolveKey()
    const cached = cachedResource<T>(cacheKey)
    const keyChanged = cacheKey !== activeKey
    activeKey = cacheKey

    if (cached) {
      data.value = cached.data
      hasResolved = true
      loading.value = false
      error.value = ''
      if (!force && Date.now() - cached.updatedAt < (options.staleTime ?? 0)) return
    } else if (keyChanged) {
      data.value = initial
      hasResolved = false
    }

    if (!quiet && !hasResolved) loading.value = true
    else refreshing.value = true
    try {
      const result = cacheKey
        ? await loadCachedResource(cacheKey, fetcher, options.cacheTime ?? 10 * 60 * 1000)
        : await fetcher()
      if (!stopped && id === generation) {
        data.value = result
        error.value = ''
        hasResolved = true
      }
    } catch (e) {
      if (!stopped && id === generation && !hasResolved) error.value = errorText(e)
    } finally {
      if (!stopped && id === generation) {
        loading.value = false
        refreshing.value = false
        if (!quiet) {
          await nextTick()
          restorePosition()
        }
      }
    }
  }
  async function tick() {
    if (stopped) return
    if (!shouldPoll(data.value)) return
    if (document.visibilityState === 'visible') await load(true)
    if (!stopped) timer = setTimeout(tick, interval)
  }
  function resumePolling() {
    if (!interval || stopped || document.visibilityState !== 'visible') return
    clearTimeout(timer)
    void tick()
  }
  onMounted(async () => {
    if (options.immediate !== false) await load(false, false)
    if (interval && !stopped) timer = setTimeout(tick, interval)
    if (interval) document.addEventListener('visibilitychange', resumePolling)
  })
  onBeforeUnmount(() => {
    stopped = true
    generation++
    clearTimeout(timer)
    if (interval) document.removeEventListener('visibilitychange', resumePolling)
  })
  return { data, error, loading, refreshing, load }
}
