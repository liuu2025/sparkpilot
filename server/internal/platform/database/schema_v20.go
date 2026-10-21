package database

// Only reservations created by the new sender have a durable send journal.
// Older reservations retain their original charging policy.
var schemaV20 = []string{
	`ALTER TABLE quota_reservations ADD COLUMN settlement_version INTEGER NOT NULL DEFAULT 0 CHECK(settlement_version IN (0,1))`,
	`ALTER TABLE quota_reservations ADD COLUMN quota_model TEXT NOT NULL DEFAULT 'legacy_douyin' CHECK(quota_model IN ('legacy_douyin','platform_account'))`,
	`CREATE TABLE quota_send_attempts (
      run_id TEXT NOT NULL REFERENCES automation_runs(id) ON DELETE CASCADE,
      conversation_id TEXT NOT NULL,
      outcome TEXT NOT NULL CHECK(outcome IN ('sending','sent','not_sent','unknown')),
      created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
      PRIMARY KEY(run_id,conversation_id)
    )`,
	`CREATE TABLE quota_settlements (
      run_id TEXT PRIMARY KEY REFERENCES quota_reservations(run_id) ON DELETE CASCADE,
      charged_count INTEGER NOT NULL CHECK(charged_count>=0),
      free_refunded INTEGER NOT NULL CHECK(free_refunded>=0),
      permanent_refunded INTEGER NOT NULL CHECK(permanent_refunded>=0),
      settled_at INTEGER NOT NULL
    )`,
}
