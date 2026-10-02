package database

var schemaV8 = []string{
	`ALTER TABLE platform_users ADD COLUMN status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','disabled'))`,
	`ALTER TABLE platform_users ADD COLUMN disabled_at INTEGER`,
	`ALTER TABLE platform_users ADD COLUMN disabled_by TEXT REFERENCES platform_users(id)`,
	`ALTER TABLE platform_users ADD COLUMN disabled_reason TEXT NOT NULL DEFAULT ''`,
	`CREATE INDEX platform_users_status_idx ON platform_users(status,created_seq)`,
}
