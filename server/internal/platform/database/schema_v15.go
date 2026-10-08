package database

// Version 15 keeps package offer withdrawal history. Offer entitlements remain
// independent records, so withdrawing an offer never changes earlier claims.
var schemaV15 = []string{
	`ALTER TABLE package_offers ADD COLUMN withdrawn_at INTEGER`,
	`ALTER TABLE package_offers ADD COLUMN withdrawn_by TEXT REFERENCES platform_users(id)`,
	`ALTER TABLE package_offers ADD COLUMN withdrawal_reason TEXT NOT NULL DEFAULT ''`,
	`CREATE INDEX package_offers_created_idx ON package_offers(created_at DESC,id DESC)`,
	`CREATE INDEX package_entitlements_source_created_idx ON package_entitlements(source,created_at DESC,id DESC)`,
}
