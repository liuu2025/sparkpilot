import { watch } from 'vue'
import { usePageQuery } from '@/shared/composables/usePageQuery'
import { useResource } from '@/shared/composables/useResource'
export function useCollection<T>(
  fetcher: (params: Record<string, string | number>) => Promise<{ items: T[]; total: number }>,
  cacheNamespace: string,
) {
  const query = usePageQuery(window.matchMedia('(min-width:768px)').matches ? 50 : 20)
  const resource = useResource(
    async () => {
      const params: Record<string, string | number> = { ...query.params.value }
      for (const name of [
        'query',
        'status',
        'owner_account',
        'credential_status',
        'target_account',
        'actor_account',
        'action',
        'douyin_uid',
        'created_from',
        'created_to',
        'duration_days',
        'code',
      ]) {
        const value = query.field(name)
        if (value) params[name] = value
      }
      const page = await fetcher(params)
      if (page.total > 0 && query.params.value.offset >= page.total)
        void query.set({ page: Math.ceil(page.total / query.size.value) }, false)
      return page
    },
    { items: [] as T[], total: 0 },
    0,
    undefined,
    {
      key: () => `${cacheNamespace}:${query.route.fullPath}`,
      staleTime: 30_000,
    },
  )
  watch(
    () => query.route.fullPath,
    () => resource.load(),
  )
  return { ...resource, query }
}
