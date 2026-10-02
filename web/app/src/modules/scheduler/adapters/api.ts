import { get } from '@/shared/api/http'
import type { JobPage } from '../domain/types'
export const queueApi = {
  list: (admin: boolean, params: object) =>
    get<JobPage>((admin ? '/admin' : '') + '/automation/jobs', params),
}
