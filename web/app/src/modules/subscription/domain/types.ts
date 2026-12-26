import type { components } from '@/shared/api/schema'
export type PlanTierPendingChange = {
  display_name: string
  daily_target_limit: number
  daily_scheduled_runs: number
  max_douyin_accounts: number
  queue_priority: number
  enabled: boolean
  sort_order: number
  effective_at: string
}
export type PlanTierConfig = {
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
  pending_change?: PlanTierPendingChange
}
export type QuotaStatus = { model: string; daily_limit: number; daily_used: number; daily_remaining: number; permanent_remaining: number; next_daily_limit?: number; next_effective_at?: string }
export type Subscription = components['schemas']['SubscriptionStatus'] & {
  long_term_authorized: boolean
  quota: QuotaStatus
  tier_code?: string
  tier_name?: string
  tier_limits?: PlanTierConfig
  tiers?: PlanTierConfig[]
}
export type QuotaLedgerEntry = { id:number; change_type:string; delta:number; balance_before:number; balance_after:number; run_id?:string; douyin_uid?:string; note?:string; created_at:string }
export type Offer = components['schemas']['PackageOffer']
export type RedemptionResult = components['schemas']['RedemptionResult']
export type EntitlementPage = components['schemas']['EntitlementPage']
export type Entitlement = components['schemas']['PackageEntitlement']
export type HubRedemption = components['schemas']['HubRedemption']
