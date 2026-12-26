import { get, put, post, key, http } from '@/shared/api/http'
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
  checkCredential: (uid: string) =>
    post('/admin/douyin/accounts/' + key(uid) + '/credential-check'),
  dryRun: (uid: string) =>
    post<{ id: string }>('/admin/automation/dry-runs', { douyin_uid: uid }),
  bindings: (params: object) =>
    get<{ bindings: Binding[]; total: number }>('/admin/douyin/bindings', params),
  loginAttempts: (params: object) =>
    get<{ attempts: LoginAttempt[]; total: number }>('/admin/douyin/login-attempts', params),
  audit: (params: object) => get<{ records: Audit[]; total: number }>('/admin/audit-log', params),
  sending: () => get<{ real_sending_enabled: boolean }>('/automation/status'),
  setSending: (enabled: boolean) =>
    put<{ real_sending_enabled: boolean }>('/admin/automation/real-sending', { enabled }),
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
  bulkGrantEstimate: () => get<{ recipient_count: number }>('/admin/subscription/grants/bulk-estimate'),
  bulkGrant: (data: PackageInput) => post<{ batch_id: string; recipient_count: number; success_count: number }>('/admin/subscription/grants/bulk', data),
  planTiers: () =>
    get<{
      tiers: Array<{
        tier_code: string
        display_name: string
        daily_target_limit: number
        daily_scheduled_runs: number
        max_douyin_accounts: number
        queue_priority: number
        is_default: boolean
        enabled: boolean
        sort_order: number
        usage_count?: number
        updated_at: string
        pending_change?: {
          display_name: string
          daily_target_limit: number
          daily_scheduled_runs: number
          max_douyin_accounts: number
          queue_priority: number
          enabled: boolean
          sort_order: number
          effective_at: string
        }
      }>
    }>('/admin/subscription/plan-tiers'),
  createPlanTier: (data: {
    display_name: string
    daily_target_limit: number
    daily_scheduled_runs: number
    max_douyin_accounts: number
    queue_priority: number
    sort_order?: number
  }) =>
    post<{
      tier_code: string
      display_name: string
      daily_target_limit: number
      daily_scheduled_runs: number
      max_douyin_accounts: number
      queue_priority: number
      is_default: boolean
      enabled: boolean
      sort_order: number
      updated_at: string
    }>('/admin/subscription/plan-tiers', data),
  updatePlanTier: (
    tier: string,
    data: {
      display_name: string
      daily_target_limit: number
      daily_scheduled_runs: number
      max_douyin_accounts: number
      queue_priority: number
      enabled?: boolean
      sort_order?: number
      effective_mode?: 'next_day' | 'immediate'
    },
  ) =>
    put<{
      tier_code: string
      display_name: string
      daily_target_limit: number
      daily_scheduled_runs: number
      max_douyin_accounts: number
      queue_priority: number
      is_default: boolean
      enabled: boolean
      sort_order: number
      updated_at: string
      pending_change?: {
        display_name: string
        daily_target_limit: number
        daily_scheduled_runs: number
        max_douyin_accounts: number
        queue_priority: number
        enabled: boolean
        sort_order: number
        effective_at: string
      }
    }>('/admin/subscription/plan-tiers/' + key(tier), data),
  deletePlanTier: (tier: string) =>
    http.delete('/admin/subscription/plan-tiers/' + key(tier)),
  quotaSettings: () => get<{ settings: Array<{ daily_limit: number; effective_at: string; created_at: string }> }>('/admin/subscription/quota-settings'),
  scheduleDailyQuota: (daily_limit: number, effective_mode: 'next_day'|'immediate') => put<{ daily_limit: number; effective_at: string }>('/admin/subscription/quota-settings', { daily_limit, effective_mode }),
  grantPermanentQuota: (target_account: string, amount: number, note: string) => post('/admin/subscription/quota-grants', { target_account, amount, note }),
  bulkQuotaGrantEstimate: () => get<{ recipient_count: number }>('/admin/subscription/quota-grants/bulk-estimate'),
  bulkGrantPermanentQuota: (request_id: string, amount: number, note: string) => post<{ batch_id: string; recipient_count: number; success_count: number }>('/admin/subscription/quota-grants/bulk', { request_id, amount, note }),
  quotaLedger: (params: object) => get<{ entries: Array<{id:number;platform_account:string;change_type:string;delta:number;balance_before:number;balance_after:number;run_id?:string;douyin_uid?:string;grant_batch_id?:string;note?:string;created_at:string}>; total:number }>('/admin/subscription/quota-ledger', params),
  longTermAuthorizations: (params: object) => get<{authorizations:Array<{id:number;platform_account:string;lifecycle_no:number;granted_at:string;revoked_at?:string;state:'active'|'revoked'|'superseded';note?:string;revocation_reason?:string}>;total:number}>('/admin/subscription/long-term',params),
  grantLongTerm: (target_account: string, note: string) => post('/admin/subscription/long-term', { target_account, note }),
  revokeLongTerm: (target_account: string, reason: string) => http.delete('/admin/subscription/long-term/' + key(target_account), { data: { reason } }),
  quotaCodes: (params: object) => get<{ codes: Array<{id:string;masked_code:string;code?:string;amount:number;status:string;created_at:string;redeemed_account?:string;redeemed_at?:string}>;total:number }>('/admin/subscription/quota-codes',params),
  generateQuotaCodes: (amount:number,count:number) => post('/admin/subscription/quota-codes',{amount,count}),
  revealQuotaCodes: (ids:string[]) => post<{codes:Array<{id:string;code:string}>}>('/admin/subscription/quota-codes/reveal',{ids}),
  copyQuotaCode: (id:string) => post<{message:string}>('/admin/subscription/quota-codes/'+key(id)+'/copy'),
  revokeQuotaCode: (id:string) => post('/admin/subscription/quota-codes/'+key(id)+'/revoke'),
}
