import { get, post, key } from '@/shared/api/http'
import type { Subscription, Offer } from '../domain/types'
export const subscriptionApi = {
  status: () => get<Subscription>('/subscription'),
  offers: () => get<{ offers: Offer[] }>('/subscription/offers'),
  claim: (id: string) => post('/subscription/offers/' + key(id) + '/claim'),
}
