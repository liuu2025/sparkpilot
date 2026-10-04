package database

// Douyin login attempts are persisted for administrator diagnostics. Sensitive
// QR content, SMS codes, browser credentials and remote-control URLs are never stored.
var schemaV13 = []string{
	`CREATE TABLE douyin_login_attempts (
      id TEXT PRIMARY KEY,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id),
      owner_lifecycle_no INTEGER NOT NULL,
      status TEXT NOT NULL CHECK(status IN (
        'starting','waiting_qr','waiting_verification','waiting_sms','identifying',
        'verifying_storage','logged_in','failed','cancelled','expired'
      )),
      message TEXT NOT NULL DEFAULT '',
      douyin_uid TEXT,
      douyin_id TEXT,
      douyin_nickname TEXT,
      result_type TEXT,
      error_code TEXT,
      error_phase TEXT,
      error_message TEXT,
      error_screenshot_id TEXT REFERENCES error_screenshots(id) ON DELETE SET NULL,
      created_at INTEGER NOT NULL,
      updated_at INTEGER NOT NULL,
      expires_at INTEGER,
      finished_at INTEGER
    )`,
	`CREATE INDEX douyin_login_attempts_created_idx ON douyin_login_attempts(created_at DESC,id DESC)`,
	`CREATE INDEX douyin_login_attempts_owner_idx ON douyin_login_attempts(owner_user_id,created_at DESC)`,
	`CREATE INDEX douyin_login_attempts_status_idx ON douyin_login_attempts(status,created_at DESC)`,
}
