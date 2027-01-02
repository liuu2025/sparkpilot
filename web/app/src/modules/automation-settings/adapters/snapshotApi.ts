import { get, post, put, key } from '@/shared/api/http'

export type TargetContentMode = 'default' | 'text' | 'emoji'

export interface SnapshotItem {
  item_key: string
  conversation_type: 1 | 2
  display_name: string
  member_count?: number
  pinned: boolean
  last_sorted_index: number
  present_in_last_sync: boolean
  selected: boolean
  content_mode?: TargetContentMode
  message_text?: string
  message_time_format?: 'none' | 'full' | 'compact'
  emoji_name?: string
  updated_at: string
}

export interface SnapshotTargetContentUpdateItem {
  item_key: string
  content_mode: TargetContentMode
  message_text: string
  message_time_format: 'none' | 'full' | 'compact'
  emoji_name: string
}

export interface ConversationSnapshot {
  douyin_uid?: string
  target_mode: 'pinned' | 'selected'
  sync_status: 'idle' | 'syncing' | 'succeeded' | 'failed'
  sync_error?: string
  total_conv_count: number
  sorted_count: number
  direct_count: number
  group_count: number
  pinned_count: number
  selected_count: number
  sync_complete: boolean
  sync_elapsed_ms: number
  sync_started_at?: string
  synced_at?: string
  updated_at?: string
  items: SnapshotItem[]
}

export interface SnapshotSelectionUpdate {
  target_mode: 'pinned' | 'selected'
  selected_keys: string[]
}

const base = (uid: string, admin: boolean) =>
  (admin ? '/admin' : '') + '/douyin-accounts/' + key(uid) + '/snapshot'

export const snapshotApi = {
  get: (uid: string, admin = false) => get<ConversationSnapshot>(base(uid, admin)),
  sync: (uid: string, admin = false) => post<ConversationSnapshot>(base(uid, admin) + '/sync'),
  saveSelection: (uid: string, payload: SnapshotSelectionUpdate) =>
    put<ConversationSnapshot>(base(uid, false) + '/selection', payload),
  saveTargetContents: (uid: string, updates: SnapshotTargetContentUpdateItem[]) =>
    put<ConversationSnapshot>(base(uid, false) + '/targets/content', { updates }),
}
