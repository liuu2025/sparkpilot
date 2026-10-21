package database

// Hub requests are durable before any remote mutation. Secrets in payload are
// encrypted by the application; public identifiers alone never authorize login.
var schemaV19 = []string{
	`CREATE TABLE hub_login_attempts (
      id TEXT PRIMARY KEY, project TEXT NOT NULL, browser_hash TEXT NOT NULL,
      purpose TEXT NOT NULL, owner_user_id TEXT NOT NULL DEFAULT '', flow TEXT NOT NULL,
      state TEXT NOT NULL, payload TEXT NOT NULL, expires_at INTEGER NOT NULL,
      lease_owner TEXT NOT NULL DEFAULT '', lease_until INTEGER NOT NULL DEFAULT 0,
      created_at INTEGER NOT NULL
    )`,
	`CREATE INDEX hub_login_browser_idx ON hub_login_attempts(project,browser_hash,purpose,flow,created_at DESC)`,
	`CREATE UNIQUE INDEX hub_login_active_idx ON hub_login_attempts(project,browser_hash,purpose,flow) WHERE state IN ('creating','pending','confirming')`,
	`CREATE TABLE hub_card_redemptions (
      seq INTEGER PRIMARY KEY AUTOINCREMENT, request_id TEXT NOT NULL UNIQUE,
      app_id TEXT NOT NULL, owner_user_id TEXT NOT NULL REFERENCES platform_users(id),
      owner_lifecycle_no INTEGER NOT NULL, hub_user_id TEXT NOT NULL,
      code_hash TEXT NOT NULL, code_ciphertext TEXT NOT NULL,
      state TEXT NOT NULL CHECK(state IN ('prepared','submitting','confirmed','credited','rejected','review')),
      card_id TEXT NOT NULL DEFAULT '', preview_json TEXT NOT NULL DEFAULT '',
      result_json TEXT NOT NULL DEFAULT '', redemption_id TEXT,
      entitlement_id INTEGER REFERENCES package_entitlements(id),
      ledger_id INTEGER REFERENCES permanent_quota_ledger(id),
      error_code TEXT NOT NULL DEFAULT '', lease_owner TEXT NOT NULL DEFAULT '',
      lease_until INTEGER NOT NULL DEFAULT 0, retry_at INTEGER NOT NULL DEFAULT 0,
      created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
      UNIQUE(app_id,redemption_id)
    )`,
	`CREATE UNIQUE INDEX hub_card_code_active_idx ON hub_card_redemptions(app_id,code_hash) WHERE state<>'rejected'`,
	`CREATE UNIQUE INDEX hub_card_owner_pending_idx ON hub_card_redemptions(owner_user_id,owner_lifecycle_no)
      WHERE state IN ('prepared','submitting','confirmed','review')`,
	// This guard also coordinates local cards, activity claims and bulk grants.
	`CREATE TRIGGER package_entitlements_hub_pending BEFORE INSERT ON package_entitlements
      WHEN EXISTS(SELECT 1 FROM hub_card_redemptions h JOIN platform_users u ON u.id=h.owner_user_id
        WHERE h.owner_user_id=NEW.owner_user_id AND h.owner_lifecycle_no=u.account_lifecycle_no
          AND h.state IN ('submitting','confirmed','review'))
      BEGIN SELECT RAISE(ABORT,'hub_redemption_pending'); END`,
}
