package database

var schemaV4 = []string{
	`ALTER TABLE douyin_accounts ADD COLUMN credential_status TEXT NOT NULL DEFAULT 'unchecked'
      CHECK(credential_status IN ('unchecked','checking','valid','invalid','mismatch','unknown'))`,
	`ALTER TABLE douyin_accounts ADD COLUMN credential_checked_at INTEGER`,
	`ALTER TABLE douyin_accounts ADD COLUMN credential_last_valid_at INTEGER`,
	`ALTER TABLE douyin_accounts ADD COLUMN credential_message TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE douyin_accounts ADD COLUMN credential_screenshot_id TEXT REFERENCES error_screenshots(id)`,
	`CREATE INDEX automation_runs_owner_created_idx ON automation_runs(owner_user_id,created_at DESC)`,
}
