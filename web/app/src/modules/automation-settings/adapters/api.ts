import { get, put, post, key } from '@/shared/api/http'
import type { Settings } from '../domain/settings'
import type { DailyUsage } from '../domain/usage'
import type { Account } from '@/modules/douyin-account/domain/types'
import type { components } from '@/shared/api/schema'
const path = (uid: string, admin: boolean) =>
  (admin ? '/admin' : '') + '/douyin/accounts/' + key(uid)
export const settingsApi = {
  get: (uid: string, admin = false) => get<Settings>(path(uid, admin) + '/automation-settings'),
  save: (
    uid: string,
    settings: Pick<
      Settings,
      'message_text' | 'include_real_time' | 'message_time_format' | 'schedule_times'
    >,
    admin = false,
  ) => put<Settings>(path(uid, admin) + '/automation-settings', settings),
  automatic: (uid: string, enabled: boolean, admin = false) =>
    put<Account>(path(uid, admin) + '/automatic-sending', { enabled }),
  test: (uid: string) =>
    post<components['schemas']['ExecutionJob']>('/automation/test-runs', { douyin_uid: uid }),
  dry: (uid: string) =>
    post<components['schemas']['AutomationRun']>('/automation/dry-runs', { douyin_uid: uid }),
  status: () => get<{ real_sending_enabled: boolean }>('/automation/status'),
  usage: (uid: string) => get<DailyUsage>('/automation/usage', { douyin_uid: uid }),
}
