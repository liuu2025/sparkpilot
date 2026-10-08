import { get, post, key } from '@/shared/api/http'
import type { Subscription, Offer, RedemptionResult, EntitlementPage } from '../domain/types'
export const subscriptionApi = {
  status: () => get<Subscription>('/subscription'),
  entitlements: (params: object) => get<EntitlementPage>('/subscription/entitlements', params),
  offers: () => get<{ offers: Offer[] }>('/subscription/offers'),
  claim: (id: string) => post('/subscription/offers/' + key(id) + '/claim'),
  redeem: (text: string) => post<RedemptionResult>('/subscription/redemptions', { text }),
}
