import { get, put, post, key } from '@/shared/api/http'
import type {
  PlatformUser,
  ManagedAccount,
  Binding,
  Audit,
  LoginAttempt,
  PackageInput,
  RedemptionCode,
  AdminPackageOffer,
  OfferClaim,
  AdminEntitlement,
} from '../domain/types'
export const adminApi = {
  users: (params: object) =>
    get<{ users: PlatformUser[]; total: number }>('/admin/platform-users', params),
  status: (account: string, status: string, reason: string) =>
    put('/admin/platform-users/' + key(account) + '/status', { status, reason }),
  accounts: (params: object) =>
    get<{ accounts: ManagedAccount[]; total: number }>('/admin/douyin/accounts', params),
  bindings: (params: object) =>
    get<{ bindings: Binding[]; total: number }>('/admin/douyin/bindings', params),
  loginAttempts: (params: object) =>
    get<{ attempts: LoginAttempt[]; total: number }>('/admin/douyin/login-attempts', params),
  audit: (params: object) => get<{ records: Audit[]; total: number }>('/admin/audit-log', params),
  sending: () => get<{ real_sending_enabled: boolean }>('/automation/status'),
  setSending: (enabled: boolean) =>
    put<{ real_sending_enabled: boolean }>('/admin/automation/real-sending', { enabled }),
  resetUsage: (account: string, uid: string, date: string) =>
    post('/admin/test-usage/reset', {
      platform_account: account,
      douyin_uid: uid,
      local_date: date,
    }),
  grant: (data: PackageInput) => post('/admin/subscription/grants', data),
  offer: (data: PackageInput) => post('/admin/subscription/offers', data),
  packageOffers: (params: object) =>
    get<{ offers: AdminPackageOffer[]; total: number }>('/admin/subscription/offers', params),
  packageOffer: (id: string) => get<AdminPackageOffer>('/admin/subscription/offers/' + key(id)),
  renamePackageOffer: (id: string, name: string) =>
    put<AdminPackageOffer>('/admin/subscription/offers/' + key(id), { name }),
  packageOfferClaims: (id: string, params: object) =>
    get<{ claims: OfferClaim[]; total: number }>(
      '/admin/subscription/offers/' + key(id) + '/claims',
      params,
    ),
  withdrawPackageOffer: (id: string, reason: string) =>
    post<AdminPackageOffer>('/admin/subscription/offers/' + key(id) + '/withdraw', { reason }),
  packageEntitlements: (params: object) =>
    get<{ entitlements: AdminEntitlement[]; total: number }>(
      '/admin/subscription/entitlements',
      params,
    ),
  redemptionCodes: (params: object) =>
    get<{ codes: RedemptionCode[]; total: number }>('/admin/subscription/codes', params),
  generateRedemptionCodes: (duration_days: number, count: number) =>
    post<{ codes: RedemptionCode[] }>('/admin/subscription/codes', { duration_days, count }),
  revealRedemptionCodes: (ids: string[]) =>
    post<{ codes: RedemptionCode[] }>('/admin/subscription/codes/reveal', { ids }),
  copyRedemptionCode: (id: string) =>
    post<{ message: string }>('/admin/subscription/codes/' + key(id) + '/copy'),
  revokeRedemptionCode: (id: string) => post('/admin/subscription/codes/' + key(id) + '/revoke'),
}
