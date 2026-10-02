import { get, key } from '@/shared/api/http'
import type { Run, RunPage, Summary, TargetPage } from '../domain/types'
const base = (admin: boolean) => (admin ? '/admin' : '') + '/automation/runs'
export const runsApi = {
  list: (admin: boolean, params: object) => get<RunPage>(base(admin), params),
  summary: (admin: boolean, params: object) => get<Summary>(base(admin) + '/summary', params),
  detail: (admin: boolean, id: string) =>
    get<Run>(base(admin) + '/' + key(id), { include_targets: false }),
  targets: (admin: boolean, id: string, params: object) =>
    get<TargetPage>(base(admin) + '/' + key(id) + '/targets', params),
}
