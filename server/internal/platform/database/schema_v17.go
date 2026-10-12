package database

// Version 17 adds long-lived permanent-quota redemption codes.
var schemaV17 = []string{
	`CREATE TABLE quota_redemption_codes (
      id TEXT PRIMARY KEY,
      code_hash TEXT NOT NULL UNIQUE,
      code_ciphertext TEXT NOT NULL,
      code_last4 TEXT NOT NULL CHECK(length(code_last4)=4),
      amount INTEGER NOT NULL CHECK(amount BETWEEN 1 AND 1000000),
      status TEXT NOT NULL DEFAULT 'unused' CHECK(status IN ('unused','redeemed','revoked')),
      created_by TEXT NOT NULL REFERENCES platform_users(id),
      created_at INTEGER NOT NULL,
      redeemed_by TEXT REFERENCES platform_users(id),
      redeemed_account TEXT,
      redeemed_lifecycle_no INTEGER CHECK(redeemed_lifecycle_no>=1),
      redeemed_at INTEGER,
      ledger_id INTEGER UNIQUE REFERENCES permanent_quota_ledger(id),
      revoked_by TEXT REFERENCES platform_users(id),
      revoked_at INTEGER,
      CHECK(
        (status='unused' AND redeemed_by IS NULL AND redeemed_at IS NULL AND ledger_id IS NULL AND revoked_by IS NULL AND revoked_at IS NULL) OR
        (status='redeemed' AND redeemed_by IS NOT NULL AND redeemed_account IS NOT NULL AND redeemed_lifecycle_no IS NOT NULL AND redeemed_at IS NOT NULL AND ledger_id IS NOT NULL AND revoked_by IS NULL AND revoked_at IS NULL) OR
        (status='revoked' AND redeemed_by IS NULL AND redeemed_at IS NULL AND ledger_id IS NULL AND revoked_by IS NOT NULL AND revoked_at IS NOT NULL)
      )
    )`,
	`CREATE INDEX quota_redemption_codes_status_created_idx ON quota_redemption_codes(status,created_at DESC,id DESC)`,
}
