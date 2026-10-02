package database

// Message time formatting is snapshotted with each queue item so later setting
// changes cannot alter an already-created task.
var schemaV12 = []string{
	`ALTER TABLE automation_settings ADD COLUMN message_time_format TEXT NOT NULL DEFAULT 'none' CHECK(message_time_format IN ('none','full','compact'))`,
	`UPDATE automation_settings SET message_time_format=CASE WHEN include_real_time=1 THEN 'full' ELSE 'none' END`,
	`ALTER TABLE execution_queue ADD COLUMN message_time_format TEXT NOT NULL DEFAULT 'none' CHECK(message_time_format IN ('none','full','compact'))`,
	`UPDATE execution_queue SET message_time_format=CASE WHEN include_real_time=1 THEN 'full' ELSE 'none' END`,
}
