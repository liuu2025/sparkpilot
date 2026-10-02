import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
export function usePageQuery(defaultSize = 20) {
  const route = useRoute(),
    router = useRouter()
  const page = computed(() => Math.max(1, Number(route.query.page) || 1))
  const size = computed(() => Math.min(100, Math.max(1, Number(route.query.size) || defaultSize)))
  const params = computed(() => ({ limit: size.value, offset: (page.value - 1) * size.value }))
  const field = (name: string, fallback = '') => String(route.query[name] || fallback)
  async function set(values: Record<string, string | number | undefined>, reset = true) {
    await router.replace({
      query: { ...route.query, ...(reset ? { page: undefined } : {}), ...values },
    })
  }
  return { page, size, params, field, set, route }
}
