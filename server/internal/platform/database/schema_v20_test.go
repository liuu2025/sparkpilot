package database

import (
	"database/sql"
	"testing"
)

func TestV20UpgradePreservesHistoricalReservationsAndLedger(t *testing.T) {
	path := t.TempDir() + "/upgrade.sqlite"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`PRAGMA foreign_keys=ON; CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY,applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, migration := range migrations {
		if migration.version >= 20 {
			break
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range migration.statements {
			if _, err = tx.Exec(statement); err != nil {
				tx.Rollback()
				t.Fatalf("v%d: %v", migration.version, err)
			}
		}
		if _, err = tx.Exec(`INSERT INTO schema_migrations(version,applied_at) VALUES(?,0)`, migration.version); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('u','100001','user','s','h');
	 INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state) VALUES('d','u','d','test',1,'{}');
	 INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at) VALUES('old','u','d','send','test','completed','{}',1);
	 INSERT INTO quota_reservations(run_id,owner_user_id,owner_lifecycle_no,douyin_uid,local_date,requested_count,selected_count,free_used,permanent_used,daily_limit,daily_used_before,daily_used_after,created_at) VALUES('old','u',1,'d','2026-10-21',6,6,2,4,2,0,2,1);
	 INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES('u',1,6,1);
	 INSERT INTO permanent_quota_ledger(id,owner_user_id,owner_lifecycle_no,change_type,delta,balance_before,balance_after,run_id,created_at) VALUES(42,'u',1,'run_reservation',-4,10,6,'old',1)`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	upgraded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	var version, balance, ledger int
	if err = upgraded.QueryRow(`SELECT settlement_version FROM quota_reservations WHERE run_id='old'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err = upgraded.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id='u'`).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if err = upgraded.QueryRow(`SELECT id FROM permanent_quota_ledger WHERE run_id='old' AND delta=-4`).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if version != 0 || balance != 6 || ledger != 42 {
		t.Fatalf("migration changed history: version=%d balance=%d ledger=%d", version, balance, ledger)
	}
	rows, err := upgraded.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("foreign key violation after upgrade")
	}
}
