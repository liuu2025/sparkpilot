package database

var schemaV6 = []string{
	`ALTER TABLE execution_queue ADD COLUMN heartbeat_at INTEGER`,
}
