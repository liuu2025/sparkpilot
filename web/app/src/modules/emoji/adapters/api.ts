import { get, post, put, key } from '@/shared/api/http'

export interface OfficialEmoji {
  id: number
  name: string
  image_url?: string
  enabled: boolean
  available: boolean
  duplicate: boolean
  sort_order: number
  synced_at?: string
  updated_at: string
}

export interface OfficialEmojiSyncState {
  status: 'idle' | 'syncing' | 'succeeded' | 'failed'
  error?: string
  douyin_uid?: string
  synced_count: number
  started_at?: string
  last_synced_at?: string
}

export interface OfficialEmojiSyncAccount {
  douyin_uid: string
  nickname: string
  owner_platform_account: string
}

export interface AdminOfficialEmojisResponse {
  emojis: OfficialEmoji[]
  sync_state: OfficialEmojiSyncState
  sync_accounts: OfficialEmojiSyncAccount[]
}

export const officialEmojiApi = {
  listPublic: () => get<{ emojis: OfficialEmoji[] }>('/official-emojis'),
  listAdmin: () => get<AdminOfficialEmojisResponse>('/admin/official-emojis'),
  sync: (douyin_uid = '') =>
    post<{ sync_state: OfficialEmojiSyncState }>('/admin/official-emojis/sync', {
      douyin_uid,
    }),
  update: (id: number, payload: { enabled?: boolean; sort_order?: number }) =>
    put<OfficialEmoji>('/admin/official-emojis/' + key(String(id)), payload),
}
