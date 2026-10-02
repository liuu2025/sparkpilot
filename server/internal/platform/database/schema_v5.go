package database

var schemaV5 = []string{
	`ALTER TABLE douyin_accounts ADD COLUMN active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1))`,
	`CREATE INDEX douyin_accounts_active_owner_idx ON douyin_accounts(owner_user_id,active,management_order)`,
	`CREATE TABLE package_offers (
      id TEXT PRIMARY KEY,
      name TEXT NOT NULL,
      validity_type TEXT NOT NULL CHECK(validity_type IN ('duration','fixed_date')),
      duration_days INTEGER CHECK(duration_days IN (7,30,90)),
      fixed_expires_at INTEGER,
      claim_start_at INTEGER NOT NULL,
      claim_end_at INTEGER NOT NULL,
      target_user_id TEXT REFERENCES platform_users(id),
      active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
      created_by TEXT NOT NULL REFERENCES platform_users(id),
      created_at INTEGER NOT NULL,
      CHECK(claim_end_at > claim_start_at),
      CHECK((validity_type='duration' AND duration_days IS NOT NULL AND fixed_expires_at IS NULL) OR
            (validity_type='fixed_date' AND duration_days IS NULL AND fixed_expires_at IS NOT NULL))
    )`,
	`CREATE INDEX package_offers_claim_idx ON package_offers(active,claim_start_at,claim_end_at)`,
	`CREATE TABLE package_entitlements (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      source TEXT NOT NULL CHECK(source IN ('offer_claim','admin_grant')),
      offer_id TEXT REFERENCES package_offers(id),
      validity_type TEXT NOT NULL CHECK(validity_type IN ('duration','fixed_date')),
      duration_days INTEGER,
      starts_at INTEGER NOT NULL,
      expires_at INTEGER NOT NULL,
      granted_by TEXT REFERENCES platform_users(id),
      created_at INTEGER NOT NULL,
      CHECK(expires_at > starts_at)
    )`,
	`CREATE UNIQUE INDEX package_entitlements_offer_claim_idx
      ON package_entitlements(offer_id,owner_user_id) WHERE offer_id IS NOT NULL`,
	`CREATE INDEX package_entitlements_owner_time_idx
      ON package_entitlements(owner_user_id,starts_at,expires_at)`,
	`CREATE TABLE daily_target_usage (
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      douyin_uid TEXT NOT NULL REFERENCES douyin_accounts(uid),
      local_date TEXT NOT NULL,
      selected_count INTEGER NOT NULL DEFAULT 0 CHECK(selected_count >= 0),
      updated_at INTEGER NOT NULL,
      PRIMARY KEY(owner_user_id,douyin_uid,local_date)
    )`,
}
