package database

var schemaV2 = []string{
	`ALTER TABLE execution_queue ADD COLUMN message_text TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE execution_queue ADD COLUMN include_real_time INTEGER NOT NULL DEFAULT 0 CHECK(include_real_time IN (0,1))`,
	`ALTER TABLE execution_queue ADD COLUMN timezone TEXT NOT NULL DEFAULT 'Asia/Shanghai'`,
	`ALTER TABLE execution_queue ADD COLUMN occurrence_key TEXT`,
	`ALTER TABLE execution_queue ADD COLUMN started_at INTEGER`,
	`ALTER TABLE execution_queue ADD COLUMN finished_at INTEGER`,
	`ALTER TABLE execution_queue ADD COLUMN failure_message TEXT`,
	`CREATE UNIQUE INDEX execution_queue_occurrence_idx ON execution_queue(occurrence_key) WHERE occurrence_key IS NOT NULL`,
}
