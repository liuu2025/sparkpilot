package database

// Version 10 introduces two explicit lifecycle boundaries:
//
//   - one platform account can be cancelled and later registered again by the
//     same verified external identity;
//   - one Douyin identity can be bound, released, and bound again without
//     granting the new binding access to an earlier owner's records.
//
// Existing data is assigned to lifecycle 1. The migration cannot reconstruct
// repeated pre-v10 bind/unbind cycles precisely, so it creates one historical
// binding per observed owner and one current binding for every active account.
var schemaV10 = []string{
	`ALTER TABLE platform_users ADD COLUMN account_lifecycle_no INTEGER NOT NULL DEFAULT 1 CHECK(account_lifecycle_no >= 1)`,
	`ALTER TABLE platform_users ADD COLUMN cancelled_at INTEGER`,
	`CREATE INDEX platform_users_cancelled_idx ON platform_users(cancelled_at,created_seq)`,
	`CREATE TABLE platform_account_lifecycles (
      user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      lifecycle_no INTEGER NOT NULL CHECK(lifecycle_no >= 1),
      started_at INTEGER NOT NULL,
      ended_at INTEGER,
      end_reason TEXT NOT NULL DEFAULT '',
      PRIMARY KEY(user_id,lifecycle_no),
      CHECK((ended_at IS NULL AND end_reason='') OR (ended_at IS NOT NULL AND end_reason<>''))
    )`,
	`INSERT INTO platform_account_lifecycles(user_id,lifecycle_no,started_at)
      SELECT id,1,created_at FROM platform_users`,
	`CREATE TABLE douyin_bindings (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      douyin_uid TEXT NOT NULL REFERENCES douyin_accounts(uid),
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id),
      owner_lifecycle_no INTEGER NOT NULL CHECK(owner_lifecycle_no >= 1),
      started_at INTEGER NOT NULL,
      ended_at INTEGER,
      end_reason TEXT NOT NULL DEFAULT '',
      FOREIGN KEY(owner_user_id,owner_lifecycle_no)
        REFERENCES platform_account_lifecycles(user_id,lifecycle_no),
      CHECK((ended_at IS NULL AND end_reason='') OR (ended_at IS NOT NULL AND end_reason<>''))
    )`,
	`CREATE INDEX douyin_bindings_owner_idx ON douyin_bindings(owner_user_id,owner_lifecycle_no,started_at,id)`,
	`CREATE INDEX douyin_bindings_uid_idx ON douyin_bindings(douyin_uid,started_at,id)`,
	`CREATE UNIQUE INDEX douyin_bindings_current_uid_idx ON douyin_bindings(douyin_uid) WHERE ended_at IS NULL`,
	`INSERT INTO douyin_bindings(douyin_uid,owner_user_id,owner_lifecycle_no,started_at,ended_at,end_reason)
      SELECT r.douyin_uid,r.owner_user_id,1,MIN(r.created_at),
        CASE WHEN a.owner_user_id=r.owner_user_id AND a.active=1 THEN NULL ELSE MAX(r.created_at) END,
        CASE WHEN a.owner_user_id=r.owner_user_id AND a.active=1 THEN '' ELSE 'historical_migration' END
      FROM automation_runs r JOIN douyin_accounts a ON a.uid=r.douyin_uid
      GROUP BY r.douyin_uid,r.owner_user_id`,
	`INSERT INTO douyin_bindings(douyin_uid,owner_user_id,owner_lifecycle_no,started_at)
      SELECT a.uid,a.owner_user_id,1,a.created_at FROM douyin_accounts a
      WHERE a.active=1 AND NOT EXISTS(
        SELECT 1 FROM douyin_bindings b WHERE b.douyin_uid=a.uid AND b.ended_at IS NULL
      )`,
	`ALTER TABLE automation_runs ADD COLUMN binding_id INTEGER REFERENCES douyin_bindings(id)`,
	`UPDATE automation_runs SET binding_id=(
        SELECT b.id FROM douyin_bindings b
        WHERE b.douyin_uid=automation_runs.douyin_uid
          AND b.owner_user_id=automation_runs.owner_user_id
        ORDER BY (b.started_at<=automation_runs.created_at) DESC,b.started_at DESC,b.id DESC LIMIT 1
      )`,
	`CREATE INDEX automation_runs_binding_created_idx ON automation_runs(binding_id,created_at DESC)`,
	`ALTER TABLE error_screenshots ADD COLUMN owner_lifecycle_no INTEGER NOT NULL DEFAULT 1 CHECK(owner_lifecycle_no >= 1)`,
	`CREATE INDEX error_screenshots_owner_lifecycle_idx ON error_screenshots(owner_user_id,owner_lifecycle_no,created_at)`,
	`ALTER TABLE package_entitlements ADD COLUMN terminated_at INTEGER`,
	`ALTER TABLE package_entitlements ADD COLUMN termination_reason TEXT NOT NULL DEFAULT ''`,
	`CREATE TRIGGER platform_user_lifecycle_after_insert AFTER INSERT ON platform_users
	  BEGIN
	    INSERT OR IGNORE INTO platform_account_lifecycles(user_id,lifecycle_no,started_at)
	    VALUES(NEW.id,NEW.account_lifecycle_no,NEW.created_at);
	  END`,
	`CREATE TRIGGER douyin_account_binding_after_insert AFTER INSERT ON douyin_accounts
	  BEGIN
	    INSERT INTO douyin_bindings(douyin_uid,owner_user_id,owner_lifecycle_no,started_at)
	    SELECT NEW.uid,NEW.owner_user_id,u.account_lifecycle_no,NEW.created_at
	    FROM platform_users u WHERE u.id=NEW.owner_user_id AND NEW.active=1
	      AND NOT EXISTS(SELECT 1 FROM douyin_bindings b WHERE b.douyin_uid=NEW.uid AND b.ended_at IS NULL);
	  END`,
	`CREATE TRIGGER automation_run_binding_after_insert AFTER INSERT ON automation_runs
	  WHEN NEW.binding_id IS NULL
	  BEGIN
	    UPDATE automation_runs SET binding_id=(SELECT b.id FROM douyin_bindings b
	      WHERE b.douyin_uid=NEW.douyin_uid AND b.owner_user_id=NEW.owner_user_id AND b.ended_at IS NULL
	      ORDER BY b.id DESC LIMIT 1) WHERE id=NEW.id;
	  END`,
}
