package database

var schemaV24 = []string{
	`CREATE TABLE official_emojis (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      name TEXT NOT NULL UNIQUE,
      image_path TEXT NOT NULL DEFAULT '',
      source_url TEXT NOT NULL DEFAULT '',
      enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
      available INTEGER NOT NULL DEFAULT 1 CHECK(available IN (0,1)),
      duplicate INTEGER NOT NULL DEFAULT 0 CHECK(duplicate IN (0,1)),
      sort_order INTEGER NOT NULL DEFAULT 0,
      synced_at INTEGER NOT NULL DEFAULT 0,
      updated_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000)
    )`,
	`CREATE INDEX IF NOT EXISTS official_emojis_available_enabled_sort_idx
      ON official_emojis(available, enabled, sort_order, id)`,
	`ALTER TABLE douyin_snapshot_targets ADD COLUMN content_mode TEXT NOT NULL DEFAULT 'default' CHECK(content_mode IN ('default','text','emoji'))`,
	`ALTER TABLE douyin_snapshot_targets ADD COLUMN message_text TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE douyin_snapshot_targets ADD COLUMN message_time_format TEXT NOT NULL DEFAULT 'none' CHECK(message_time_format IN ('none','full','compact'))`,
	`ALTER TABLE douyin_snapshot_targets ADD COLUMN emoji_name TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE automation_settings ADD COLUMN default_content_type TEXT NOT NULL DEFAULT 'text' CHECK(default_content_type IN ('text','emoji'))`,
	`ALTER TABLE automation_settings ADD COLUMN default_emoji_name TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE execution_queue ADD COLUMN default_content_type TEXT NOT NULL DEFAULT 'text' CHECK(default_content_type IN ('text','emoji'))`,
	`ALTER TABLE execution_queue ADD COLUMN default_emoji_name TEXT NOT NULL DEFAULT ''`,
}
