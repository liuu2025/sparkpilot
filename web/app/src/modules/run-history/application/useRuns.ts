import { computed, watch } from 'vue'
import { usePageQuery } from '@/shared/composables/usePageQuery'
import { useResource } from '@/shared/composables/useResource'
import { dateRange } from '@/shared/lib/format'
import { runsApi } from '../adapters/api'
import { emptySummary } from '../domain/types'
export function useRuns(admin: boolean) {
  const desktop = window.matchMedia('(min-width:768px)').matches
  const query = usePageQuery(desktop ? (admin ? 50 : 20) : 10)
  const filters = computed(() => {
    const days = Number(query.field('days', admin ? '1' : '7'))
    return {
      ...(days ? dateRange(days) : {}),
      query: query.field('query'),
      owner_account: admin ? query.field('owner_account') : undefined,
      douyin_uid: query.field('douyin_uid'),
      status: query.field('status'),
      source: query.field('source'),
      method: query.field('method'),
      has_failures: query.field('has_failures'),
      ...(query.field('from')
        ? { created_from: new Date(query.field('from') + 'T00:00:00+08:00').toISOString() }
        : {}),
      ...(query.field('to')
        ? {
            created_to: new Date(
              new Date(query.field('to') + 'T00:00:00+08:00').getTime() + 86400000,
            ).toISOString(),
          }
        : {}),
    }
  })
  const resource = useResource(
    async () => {
      const [page, summary] = await Promise.all([
        runsApi.list(admin, { ...filters.value, ...query.params.value }),
        runsApi.summary(admin, filters.value),
      ])
      if (page.total > 0 && query.params.value.offset >= page.total)
        void query.set({ page: Math.ceil(page.total / query.size.value) }, false)
      return { ...page, summary }
    },
    { runs: [], total: 0, summary: emptySummary },
    0,
    undefined,
    {
      key: () => `runs:${admin ? 'admin' : 'user'}:${query.route.fullPath}`,
      staleTime: 30_000,
    },
  )
  watch(
    () => query.route.fullPath,
    () => resource.load(),
  )
  return { ...resource, query, filters }
}
