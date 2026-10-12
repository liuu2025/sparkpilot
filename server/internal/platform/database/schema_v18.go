package database

// Version 18 records idempotent batches when an administrator grants
// permanent quota to every currently active ordinary platform account.
var schemaV18 = []string{
	`CREATE TABLE quota_grant_batches (
      id TEXT PRIMARY KEY,
      amount INTEGER NOT NULL CHECK(amount BETWEEN 1 AND 1000000),
      recipient_count INTEGER NOT NULL CHECK(recipient_count>=0),
      success_count INTEGER NOT NULL DEFAULT 0 CHECK(success_count>=0),
      note TEXT NOT NULL DEFAULT '',
      created_by TEXT NOT NULL REFERENCES platform_users(id),
      created_at INTEGER NOT NULL
    )`,
	`ALTER TABLE permanent_quota_ledger ADD COLUMN grant_batch_id TEXT REFERENCES quota_grant_batches(id)`,
	`CREATE INDEX permanent_quota_ledger_batch_idx ON permanent_quota_ledger(grant_batch_id,id) WHERE grant_batch_id IS NOT NULL`,
}
