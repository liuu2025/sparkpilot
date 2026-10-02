import { get, post } from '@/shared/api/http'
import type { User, Attempt } from '../domain/types'
export const identityApi = {
  me: () => get<User>('/auth/me'),
  logout: () => post<void>('/auth/logout'),
  start: (purpose = 'login') => post<Attempt>('/auth/wechat/attempts', { purpose }),
  check: (id: string) => get<Attempt>('/auth/wechat/attempts/' + encodeURIComponent(id)),
  codeLogin: (code: string) =>
    post<{ user: User; registered: boolean }>('/auth/wechat/code-login', { code }),
}
