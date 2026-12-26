package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestSchemaV22CreatesConversationSnapshotTables(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var applied int
	if err = db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=22`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != 1 {
		t.Fatalf("expected migration 22 applied once, got %d", applied)
	}
	for _, table := range []string{"douyin_conversation_snapshots", "douyin_snapshot_targets"} {
		var exists int
		if err = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists != 1 {
			t.Fatalf("expected table %s to exist", table)
		}
	}
}

func TestSchemaV21UpgradesToV22PreservingExistingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = raw.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err = raw.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.version >= 22 {
			continue
		}
		tx, beginErr := raw.Begin()
		if beginErr != nil {
			raw.Close()
			t.Fatal(beginErr)
		}
		for _, stmt := range m.statements {
			if _, execErr := tx.Exec(stmt); execErr != nil {
				tx.Rollback()
				raw.Close()
				t.Fatalf("apply v%d: %v", m.version, execErr)
			}
		}
		if _, execErr := tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES (?, 1700000000000)`, m.version); execErr != nil {
			tx.Rollback()
			raw.Close()
			t.Fatal(execErr)
		}
		if commitErr := tx.Commit(); commitErr != nil {
			raw.Close()
			t.Fatal(commitErr)
		}
	}

	// Seed synthetic v21 production-like records.
	seed := []string{
		`INSERT INTO platform_users(id,account,role,password_salt,password_hash,status,auth_method,account_lifecycle_no)
		 VALUES('u1','100001','user','salt','hash','active','external',1)`,
		`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,automatic_sending_enabled,storage_state,credential_status,active)
		 VALUES('dy1','u1','123456','旧版抖音号',1,1,X'7B7D','valid',1)`,
		`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at,binding_id)
		 VALUES('run-legacy','u1','dy1','send','scheduled','completed','{"id":"run-legacy","status":"completed","selected_target_count":1,"verified_count":1,"targets":[{"conversation_id":"c1","status":"sent"}]}',1700000000000,(SELECT id FROM douyin_bindings WHERE douyin_uid='dy1' AND ended_at IS NULL))`,
		`INSERT INTO automation_targets(run_id,conversation_id,status,conversation_type,snapshot_index,locate_attempts,send_attempts,updated_at,payload_json)
		 VALUES('run-legacy','c1','sent',1,0,1,1,1700000000000,'{"conversation_id":"c1","status":"sent","fast_scan_seen":true,"locate_attempts":1}')`,
		`INSERT INTO automation_errors(run_id,conversation_id,code,phase,message,retryable,occurred_at,screenshot_id,details_json)
		 VALUES('run-legacy','c1','send_unknown','send','msg',0,1700000000000,'shot-1','{}')`,
	}
	for _, stmt := range seed {
		if _, err = raw.Exec(stmt); err != nil {
			raw.Close()
			t.Fatal(err)
		}
	}
	if err = raw.Close(); err != nil {
		t.Fatal(err)
	}

	// Open with production migration path to upgrade v21 -> v22.
	upgraded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()

	var versionCount, userCount, runCount, targetCount, errorCount int
	if err = upgraded.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=22`).Scan(&versionCount); err != nil {
		t.Fatal(err)
	}
	if err = upgraded.QueryRow(`SELECT COUNT(*) FROM platform_users`).Scan(&userCount); err != nil {
		t.Fatal(err)
	}
	if err = upgraded.QueryRow(`SELECT COUNT(*) FROM automation_runs WHERE id='run-legacy'`).Scan(&runCount); err != nil {
		t.Fatal(err)
	}
	if err = upgraded.QueryRow(`SELECT COUNT(*) FROM automation_targets WHERE run_id='run-legacy'`).Scan(&targetCount); err != nil {
		t.Fatal(err)
	}
	if err = upgraded.QueryRow(`SELECT COUNT(*) FROM automation_errors WHERE screenshot_id='shot-1'`).Scan(&errorCount); err != nil {
		t.Fatal(err)
	}
	if versionCount != 1 || userCount != 1 || runCount != 1 || targetCount != 1 || errorCount != 1 {
		t.Fatalf("unexpected post-upgrade counts: v22=%d users=%d runs=%d targets=%d errors=%d", versionCount, userCount, runCount, targetCount, errorCount)
	}
	for _, idx := range []string{"idx_snapshot_targets_binding_order", "idx_snapshot_targets_binding_selected", "automation_errors_screenshot_idx", "douyin_accounts_cred_screenshot_idx"} {
		var exists int
		if err = upgraded.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name=?`, idx).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists != 1 {
			t.Fatalf("expected index %s to exist after upgrade", idx)
		}
	}
}
