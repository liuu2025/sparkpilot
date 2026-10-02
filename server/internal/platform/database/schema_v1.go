package database

var schemaV1 = []string{
	`CREATE TABLE platform_users (
      created_seq INTEGER PRIMARY KEY AUTOINCREMENT,
      id TEXT NOT NULL UNIQUE,
      account TEXT NOT NULL UNIQUE,
      role TEXT NOT NULL CHECK(role IN ('admin','user')),
      password_salt TEXT NOT NULL,
      password_hash TEXT NOT NULL,
      created_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000)
    )`,
	`CREATE TABLE platform_sessions (
      token_hash TEXT PRIMARY KEY,
      user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      expires_at INTEGER NOT NULL,
      created_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000)
    )`,
	`CREATE INDEX platform_sessions_expiry_idx ON platform_sessions(expires_at)`,
	`CREATE TABLE douyin_accounts (
      uid TEXT PRIMARY KEY,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      douyin_id TEXT NOT NULL,
      nickname TEXT NOT NULL,
      management_order INTEGER NOT NULL,
      automatic_sending_enabled INTEGER NOT NULL DEFAULT 0 CHECK(automatic_sending_enabled IN (0,1)),
      storage_state BLOB NOT NULL,
      created_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000),
      updated_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000),
      UNIQUE(owner_user_id, management_order)
    )`,
	`CREATE INDEX douyin_accounts_owner_idx ON douyin_accounts(owner_user_id, management_order)`,
	`CREATE TABLE automation_settings (
      douyin_uid TEXT PRIMARY KEY REFERENCES douyin_accounts(uid) ON DELETE CASCADE,
      message_text TEXT NOT NULL DEFAULT '',
      include_real_time INTEGER NOT NULL DEFAULT 0 CHECK(include_real_time IN (0,1)),
      schedule_first_minute INTEGER CHECK(schedule_first_minute BETWEEN 0 AND 1439),
      schedule_second_minute INTEGER CHECK(schedule_second_minute BETWEEN 0 AND 1439),
      timezone TEXT NOT NULL DEFAULT 'Asia/Shanghai',
      updated_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000),
      CHECK(schedule_second_minute IS NULL OR schedule_first_minute IS NOT NULL),
      CHECK(schedule_second_minute IS NULL OR
        (abs(schedule_first_minute - schedule_second_minute) >= 120 AND
         abs(schedule_first_minute - schedule_second_minute) <= 1320))
    )`,
	`CREATE TABLE automation_runs (
      id TEXT PRIMARY KEY,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      douyin_uid TEXT NOT NULL REFERENCES douyin_accounts(uid) ON DELETE CASCADE,
      mode TEXT NOT NULL,
      source TEXT NOT NULL DEFAULT 'dry_run' CHECK(source IN ('scheduled','test','dry_run')),
      status TEXT NOT NULL,
      scheduled_for INTEGER,
      queued_at INTEGER,
      started_at INTEGER,
      finished_at INTEGER,
      payload_json BLOB NOT NULL,
      created_at INTEGER NOT NULL
    )`,
	`CREATE INDEX automation_runs_owner_idx ON automation_runs(owner_user_id, created_at DESC)`,
	`CREATE TABLE automation_targets (
      run_id TEXT NOT NULL REFERENCES automation_runs(id) ON DELETE CASCADE,
      conversation_id TEXT NOT NULL,
      status TEXT NOT NULL,
      conversation_type INTEGER NOT NULL,
      snapshot_index INTEGER NOT NULL,
      locate_attempts INTEGER NOT NULL,
      send_attempts INTEGER NOT NULL,
      updated_at INTEGER NOT NULL,
      payload_json BLOB NOT NULL,
      PRIMARY KEY(run_id, conversation_id)
    )`,
	`CREATE TABLE automation_errors (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      run_id TEXT NOT NULL REFERENCES automation_runs(id) ON DELETE CASCADE,
      conversation_id TEXT,
      code TEXT NOT NULL,
      phase TEXT NOT NULL,
      message TEXT NOT NULL,
      retryable INTEGER NOT NULL,
      occurred_at INTEGER NOT NULL,
      screenshot_id TEXT,
      details_json BLOB
    )`,
	`CREATE INDEX automation_errors_run_idx ON automation_errors(run_id, occurred_at)`,
	`CREATE TABLE error_screenshots (
      id TEXT PRIMARY KEY,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      relative_path TEXT NOT NULL UNIQUE,
      created_at INTEGER NOT NULL,
      expires_at INTEGER,
      deleted_at INTEGER
    )`,
	`CREATE INDEX error_screenshots_expiry_idx ON error_screenshots(expires_at, deleted_at)`,
	`CREATE TABLE execution_queue (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      douyin_uid TEXT NOT NULL REFERENCES douyin_accounts(uid) ON DELETE CASCADE,
      source TEXT NOT NULL CHECK(source IN ('scheduled','test')),
      ready_at INTEGER NOT NULL,
      scheduled_for INTEGER,
      status TEXT NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','running','completed','cancelled')),
      run_id TEXT REFERENCES automation_runs(id),
      created_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000)
    )`,
	`CREATE INDEX execution_queue_ready_idx ON execution_queue(status, ready_at, id)`,
	`CREATE TABLE daily_test_usage (
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      douyin_uid TEXT NOT NULL REFERENCES douyin_accounts(uid) ON DELETE CASCADE,
      local_date TEXT NOT NULL,
      used_count INTEGER NOT NULL DEFAULT 0 CHECK(used_count >= 0),
      updated_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000),
      PRIMARY KEY(owner_user_id, douyin_uid, local_date)
    )`,
	`CREATE TABLE admin_audit_log (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      admin_user_id TEXT NOT NULL REFERENCES platform_users(id),
      action TEXT NOT NULL,
      target_user_id TEXT,
      douyin_uid TEXT,
      details_json BLOB,
      created_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000)
    )`,
}
