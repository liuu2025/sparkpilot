import { get, post } from '@/shared/api/http'
import type { User, Attempt } from '../domain/types'
export interface LocalTestAccount { account: string; role: string }
export const identityApi = {
  me: () => get<User>('/auth/me'),
  logout: () => post<void>('/auth/logout'),
  start: (purpose = 'login') => post<Attempt>('/auth/wechat/attempts', { purpose }),
  check: (id: string) => get<Attempt>('/auth/wechat/attempts/' + encodeURIComponent(id)),
  codeLogin: (code: string) =>
    post<{ user: User; registered: boolean }>('/auth/wechat/code-login', { code }),
  localTestAccounts: () => get<{ accounts: LocalTestAccount[] }>('/auth/local-test-accounts'),
  localTestLogin: (account: string) => post<{ user: User }>('/auth/local-test-login', { account }),
}
