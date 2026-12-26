package database

var schemaV22 = []string{
	`CREATE TABLE douyin_conversation_snapshots (
      binding_id INTEGER PRIMARY KEY REFERENCES douyin_bindings(id) ON DELETE CASCADE,
      douyin_uid TEXT NOT NULL,
      target_mode TEXT NOT NULL DEFAULT 'pinned' CHECK(target_mode IN ('pinned','selected')),
      sync_status TEXT NOT NULL DEFAULT 'idle' CHECK(sync_status IN ('idle','syncing','succeeded','failed')),
      sync_error TEXT NOT NULL DEFAULT '',
      total_conv_count INTEGER NOT NULL DEFAULT 0 CHECK(total_conv_count >= 0),
      sorted_count INTEGER NOT NULL DEFAULT 0 CHECK(sorted_count >= 0),
      direct_count INTEGER NOT NULL DEFAULT 0 CHECK(direct_count >= 0),
      group_count INTEGER NOT NULL DEFAULT 0 CHECK(group_count >= 0),
      pinned_count INTEGER NOT NULL DEFAULT 0 CHECK(pinned_count >= 0),
      sync_complete INTEGER NOT NULL DEFAULT 0 CHECK(sync_complete IN (0,1)),
      sync_elapsed_ms INTEGER NOT NULL DEFAULT 0 CHECK(sync_elapsed_ms >= 0),
      sync_started_at INTEGER,
      synced_at INTEGER,
      updated_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000)
    )`,
	`CREATE TABLE douyin_snapshot_targets (
      binding_id INTEGER NOT NULL REFERENCES douyin_bindings(id) ON DELETE CASCADE,
      item_key TEXT NOT NULL,
      conversation_id TEXT NOT NULL,
      short_id TEXT NOT NULL DEFAULT '',
      conversation_type INTEGER NOT NULL CHECK(conversation_type IN (1,2)),
      display_name TEXT NOT NULL DEFAULT '',
      member_count INTEGER,
      pinned INTEGER NOT NULL DEFAULT 0 CHECK(pinned IN (0,1)),
      last_sorted_index INTEGER NOT NULL DEFAULT -1,
      present_in_last_sync INTEGER NOT NULL DEFAULT 1 CHECK(present_in_last_sync IN (0,1)),
      selected INTEGER NOT NULL DEFAULT 0 CHECK(selected IN (0,1)),
      updated_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000),
      PRIMARY KEY(binding_id, conversation_id),
      UNIQUE(binding_id, item_key)
    )`,
	`CREATE INDEX idx_snapshot_targets_binding_order
      ON douyin_snapshot_targets(binding_id, present_in_last_sync DESC, last_sorted_index ASC, conversation_id ASC)`,
	`CREATE INDEX idx_snapshot_targets_binding_selected
      ON douyin_snapshot_targets(binding_id, selected) WHERE selected = 1`,
	`CREATE INDEX IF NOT EXISTS automation_errors_screenshot_idx
      ON automation_errors(screenshot_id) WHERE screenshot_id IS NOT NULL`,
	`CREATE INDEX IF NOT EXISTS douyin_accounts_cred_screenshot_idx
      ON douyin_accounts(credential_screenshot_id) WHERE credential_screenshot_id IS NOT NULL`,
}
