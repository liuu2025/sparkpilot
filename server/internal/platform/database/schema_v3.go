package database

var schemaV3 = []string{
	`CREATE TABLE system_settings (
      key TEXT PRIMARY KEY,
      bool_value INTEGER NOT NULL CHECK(bool_value IN (0,1)),
      updated_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000),
      updated_by TEXT REFERENCES platform_users(id)
    )`,
	`INSERT INTO system_settings(key,bool_value) VALUES('real_sending_enabled',0)`,
}
