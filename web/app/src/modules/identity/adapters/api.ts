import { get, post } from '@/shared/api/http'
import type { User, Attempt } from '../domain/types'
export interface LocalTestAccount { account: string; role: string }
let contextPending: Promise<void> | null = null
async function ensureVerificationContext() {
  if (!contextPending) contextPending = get<void>('/auth/wechat/context').finally(() => { contextPending = null })
  await contextPending
}
export const identityApi = {
  me: () => get<User>('/auth/me'),
  logout: () => post<void>('/auth/logout'),
  start: async (purpose = 'login') => {
    await ensureVerificationContext()
    return post<Attempt>('/auth/wechat/attempts', { purpose })
  },
  check: (id: string) => get<Attempt>('/auth/wechat/attempts/' + encodeURIComponent(id)),
  codeLogin: async (code: string) => {
    await ensureVerificationContext()
    return post<{ user: User; registered: boolean }>('/auth/wechat/code-login', { code })
  },
  currentCodeLogin: () => get<{ attempt: Attempt | null }>('/auth/wechat/code-login'),
  localTestAccounts: () => get<{ accounts: LocalTestAccount[] }>('/auth/local-test-accounts'),
  localTestLogin: (account: string) => post<{ user: User }>('/auth/local-test-login', { account }),
}
