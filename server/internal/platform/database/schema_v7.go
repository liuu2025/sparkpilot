package database

var schemaV7 = []string{
	`CREATE TABLE douyin_account_ownership_history (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      douyin_uid TEXT NOT NULL REFERENCES douyin_accounts(uid) ON DELETE CASCADE,
      previous_owner_user_id TEXT REFERENCES platform_users(id),
      new_owner_user_id TEXT NOT NULL REFERENCES platform_users(id),
      event_type TEXT NOT NULL CHECK(event_type IN ('initial_bind','rebind','transfer')),
      login_session_id TEXT,
      created_at INTEGER NOT NULL
    )`,
	`CREATE INDEX douyin_account_ownership_history_account_idx
      ON douyin_account_ownership_history(douyin_uid,created_at,id)`,
}
