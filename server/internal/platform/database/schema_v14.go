package database

// Version 14 adds permanent duration redemption codes. Full codes are encrypted
// by the application; only a SHA-256 lookup hash and the final four characters
// remain directly queryable in SQLite.
var schemaV14 = []string{
	`ALTER TABLE package_entitlements RENAME TO package_entitlements_v13`,
	`CREATE TABLE package_entitlements (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      source TEXT NOT NULL CHECK(source IN ('offer_claim','admin_grant','redemption_code')),
      offer_id TEXT REFERENCES package_offers(id),
      validity_type TEXT NOT NULL CHECK(validity_type IN ('duration','fixed_date')),
      duration_days INTEGER,
      starts_at INTEGER NOT NULL,
      expires_at INTEGER NOT NULL,
      granted_by TEXT REFERENCES platform_users(id),
      created_at INTEGER NOT NULL,
      terminated_at INTEGER,
      termination_reason TEXT NOT NULL DEFAULT '',
      CHECK(expires_at > starts_at)
    )`,
	`INSERT INTO package_entitlements(id,owner_user_id,source,offer_id,validity_type,duration_days,
      starts_at,expires_at,granted_by,created_at,terminated_at,termination_reason)
      SELECT id,owner_user_id,source,offer_id,validity_type,duration_days,starts_at,expires_at,
        granted_by,created_at,terminated_at,termination_reason FROM package_entitlements_v13`,
	`DROP TABLE package_entitlements_v13`,
	`CREATE UNIQUE INDEX package_entitlements_offer_claim_idx
      ON package_entitlements(offer_id,owner_user_id) WHERE offer_id IS NOT NULL`,
	`CREATE INDEX package_entitlements_owner_time_idx
      ON package_entitlements(owner_user_id,starts_at,expires_at)`,
	`CREATE TABLE package_redemption_codes (
      id TEXT PRIMARY KEY,
      code_hash TEXT NOT NULL UNIQUE,
      code_ciphertext TEXT NOT NULL,
      code_last4 TEXT NOT NULL CHECK(length(code_last4)=4),
      duration_days INTEGER NOT NULL CHECK(duration_days BETWEEN 1 AND 365),
      status TEXT NOT NULL DEFAULT 'unused' CHECK(status IN ('unused','redeemed','revoked')),
      created_by TEXT NOT NULL REFERENCES platform_users(id),
      created_at INTEGER NOT NULL,
      redeemed_by TEXT REFERENCES platform_users(id),
      redeemed_account TEXT,
      redeemed_lifecycle_no INTEGER CHECK(redeemed_lifecycle_no >= 1),
      redeemed_at INTEGER,
      entitlement_id INTEGER UNIQUE REFERENCES package_entitlements(id),
      revoked_by TEXT REFERENCES platform_users(id),
      revoked_at INTEGER,
      CHECK(
        (status='unused' AND redeemed_by IS NULL AND redeemed_at IS NULL AND entitlement_id IS NULL AND revoked_by IS NULL AND revoked_at IS NULL) OR
        (status='redeemed' AND redeemed_by IS NOT NULL AND redeemed_account IS NOT NULL AND redeemed_lifecycle_no IS NOT NULL AND redeemed_at IS NOT NULL AND entitlement_id IS NOT NULL AND revoked_by IS NULL AND revoked_at IS NULL) OR
        (status='revoked' AND redeemed_by IS NULL AND redeemed_at IS NULL AND entitlement_id IS NULL AND revoked_by IS NOT NULL AND revoked_at IS NOT NULL)
      )
    )`,
	`CREATE INDEX package_redemption_codes_status_created_idx
      ON package_redemption_codes(status,created_at DESC,id DESC)`,
	`CREATE INDEX package_redemption_codes_redeemed_account_idx
      ON package_redemption_codes(redeemed_account,redeemed_at DESC)`,
	`CREATE INDEX package_redemption_codes_duration_idx
      ON package_redemption_codes(duration_days,created_at DESC)`,
}
