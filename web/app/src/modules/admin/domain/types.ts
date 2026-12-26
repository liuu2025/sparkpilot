import type { components } from '@/shared/api/schema'
export type PlatformUser = components['schemas']['AdminPlatformUser']
export type ManagedAccount = components['schemas']['AdminDouyinAccount']
export type Binding = components['schemas']['DouyinBinding']
export type Audit = components['schemas']['AuditRecord']
export type LoginAttempt = components['schemas']['DouyinLoginAttempt']
export type RedemptionCode = components['schemas']['RedemptionCode']
export type AdminPackageOffer = components['schemas']['AdminPackageOffer']
export type OfferClaim = components['schemas']['OfferClaim']
export type AdminEntitlement = components['schemas']['AdminEntitlement']
export interface PackageInput {
  request_id?: string
  tier_code?: string
  target_account?: string
  validity_type: 'duration' | 'fixed_date'
  duration_days?: number
  fixed_expires_at?: string
  name?: string
  claim_start_at?: string
  claim_end_at?: string
}
