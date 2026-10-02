package database

// Global and per-account report paging uses a stable timestamp + ID order.
var schemaV11 = []string{
	`CREATE INDEX automation_runs_created_id_idx ON automation_runs(created_at DESC,id DESC)`,
	`CREATE INDEX automation_runs_status_created_idx ON automation_runs(status,created_at DESC,id DESC)`,
	`CREATE INDEX automation_runs_uid_created_idx ON automation_runs(douyin_uid,created_at DESC,id DESC)`,
}
