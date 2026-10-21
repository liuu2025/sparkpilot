import { get, post, remove, key } from '@/shared/api/http'
import type { Account, AccountPage, LoginSession } from '../domain/types'
export const accountApi = {
  list: () => get<AccountPage>('/douyin/accounts'),
  remove: (uid: string) => remove('/douyin/accounts/' + key(uid)),
  check: (uid: string) => post('/douyin/accounts/' + key(uid) + '/credential-check'),
  start: (expectedUID = '') => post<LoginSession>('/douyin/login-sessions', expectedUID ? { expected_uid: expectedUID } : {}),
  current: () => get<{ session: LoginSession | null }>('/douyin/login-sessions/current'),
  status: (id: string) => get<LoginSession>('/douyin/login-sessions/' + key(id)),
  action: (id: string, kind: string, code = '') =>
    post('/douyin/login-sessions/' + key(id) + '/actions', { kind, ...(code ? { code } : {}) }),
  link: (id: string) =>
    get<{
      qr_link: string
      qr_version: string
      can_launch_app: boolean
      app_launch_url?: string
      app_launch_fallback_url?: string
    }>(
      '/douyin/login-sessions/' + key(id) + '/qr-link',
    ),
  adminAccount: (uid: string) =>
    get<Account & { owner_platform_account: string }>('/admin/douyin/accounts/' + key(uid)),
}
