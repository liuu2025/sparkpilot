import { onMounted, onBeforeUnmount, shallowRef, ref, nextTick } from 'vue'
import { restorePosition } from '../lib/scroll'
import { errorText } from '../lib/format'
export function useResource<T>(
  fetcher: () => Promise<T>,
  initial: T,
  interval = 0,
  shouldPoll: (value: T) => boolean = () => true,
) {
  const data = shallowRef<T>(initial),
    error = ref(''),
    loading = ref(true)
  let generation = 0,
    stopped = false,
    timer: ReturnType<typeof setTimeout> | undefined
  async function load(quiet = false) {
    const id = ++generation
    if (!quiet) loading.value = true
    try {
      const result = await fetcher()
      if (!stopped && id === generation) {
        data.value = result
        error.value = ''
      }
    } catch (e) {
      if (!stopped && id === generation) error.value = errorText(e)
    } finally {
      if (!stopped && id === generation) {
        loading.value = false
        await nextTick()
        restorePosition()
      }
    }
  }
  async function tick() {
    if (stopped) return
    if (!shouldPoll(data.value)) return
    if (document.visibilityState === 'visible') await load(true)
    if (!stopped) timer = setTimeout(tick, interval)
  }
  onMounted(async () => {
    await load()
    if (interval && !stopped) timer = setTimeout(tick, interval)
  })
  onBeforeUnmount(() => {
    stopped = true
    generation++
    clearTimeout(timer)
  })
  return { data, error, loading, load }
}
