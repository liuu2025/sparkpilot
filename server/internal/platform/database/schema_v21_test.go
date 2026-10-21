package database

import (
	"database/sql"
	"testing"
)

func TestV21BackfillUsesSuccessfulLoginsAndKeepsOldBindingsRoutine(t *testing.T) {
	db, err := sql.Open("sqlite", t.TempDir()+"/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA foreign_keys=ON; CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY,applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.version >= 21 {
			break
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range m.statements {
			if _, err = tx.Exec(statement); err != nil {
				tx.Rollback()
				t.Fatalf("v%d: %v", m.version, err)
			}
		}
		if _, err = tx.Exec(`INSERT INTO schema_migrations VALUES(?,0)`, m.version); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('u','100001','user','s','h');
	 INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state,created_at,updated_at,credential_last_valid_at) VALUES('a','u','a','a',1,'{}',100,999,999),('b','u','b','b',2,'{}',100,999,999);
	 INSERT INTO douyin_login_attempts(id,owner_user_id,owner_lifecycle_no,status,douyin_uid,created_at,updated_at,finished_at) VALUES('success','u',1,'logged_in','a',200,300,300),('failure','u',1,'failed','a',400,500,500)`)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	var stage string
	var last sql.NullInt64
	if err = db.QueryRow(`SELECT m.stage,m.last_login_at FROM douyin_login_maintenance m JOIN douyin_bindings b ON b.id=m.binding_id WHERE b.douyin_uid='a'`).Scan(&stage, &last); err != nil {
		t.Fatal(err)
	}
	if stage != "routine" || !last.Valid || last.Int64 != 300 {
		t.Fatalf("a stage=%s last=%+v", stage, last)
	}
	if err = db.QueryRow(`SELECT m.stage,m.last_login_at FROM douyin_login_maintenance m JOIN douyin_bindings b ON b.id=m.binding_id WHERE b.douyin_uid='b'`).Scan(&stage, &last); err != nil {
		t.Fatal(err)
	}
	if stage != "routine" || last.Valid {
		t.Fatalf("unknown history invented timestamp: stage=%s last=%+v", stage, last)
	}
	var recorded bool
	if err = db.QueryRow(`SELECT maintenance_recorded FROM douyin_login_attempts WHERE id='success'`).Scan(&recorded); err != nil || !recorded {
		t.Fatalf("old success replayable: recorded=%v err=%v", recorded, err)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("foreign key violation")
	}
}
