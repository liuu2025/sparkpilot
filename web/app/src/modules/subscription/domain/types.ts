import type { components } from '@/shared/api/schema'
export type QuotaStatus = { model: string; daily_limit: number; daily_used: number; daily_remaining: number; permanent_remaining: number; next_daily_limit?: number; next_effective_at?: string }
export type Subscription = components['schemas']['SubscriptionStatus'] & { long_term_authorized: boolean; quota: QuotaStatus }
export type QuotaLedgerEntry = { id:number; change_type:string; delta:number; balance_before:number; balance_after:number; run_id?:string; douyin_uid?:string; note?:string; created_at:string }
export type Offer = components['schemas']['PackageOffer']
export type RedemptionResult = components['schemas']['RedemptionResult']
export type EntitlementPage = components['schemas']['EntitlementPage']
export type Entitlement = components['schemas']['PackageEntitlement']
export type HubRedemption = components['schemas']['HubRedemption']
