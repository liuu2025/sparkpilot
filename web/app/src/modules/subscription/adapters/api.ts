import { get, post, key } from '@/shared/api/http'
import type { Subscription, Offer, RedemptionResult, EntitlementPage, QuotaLedgerEntry, HubRedemption } from '../domain/types'
export const subscriptionApi = {
  hubRedemptions: () => get<{ enabled: boolean; records: HubRedemption[] }>('/subscription/hub-redemptions'),
  redeemHub: (code: string) => post<HubRedemption>('/subscription/hub-redemptions', { code }),
  status: () => get<Subscription>('/subscription'),
  entitlements: (params: object) => get<EntitlementPage>('/subscription/entitlements', params),
  offers: () => get<{ offers: Offer[] }>('/subscription/offers'),
  claim: (id: string) => post('/subscription/offers/' + key(id) + '/claim'),
  redeem: (text: string) => post<RedemptionResult>('/subscription/redemptions', { text }),
  quotaLedger: (params: object) => get<{ entries: QuotaLedgerEntry[]; total: number }>('/subscription/quota-ledger', params),
  redeemQuota: (text:string) => post<{amount:number;balance:number;already_redeemed:boolean}>('/subscription/quota-redemptions',{text}),
}
