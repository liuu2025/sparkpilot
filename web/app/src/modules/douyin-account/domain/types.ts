import type { components } from '@/shared/api/schema'
export type Account = components['schemas']['DouyinAccount']
export type LoginSession = components['schemas']['LoginSession']
export type AccountPage = {
  accounts: Account[]
  account_limit: number | null
  remaining_slots: number | null
}
