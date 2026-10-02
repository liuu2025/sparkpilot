package database

import "testing"

func TestMigrationsAndScheduleGap(t *testing.T) {
	db, err := Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('u','1','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state) VALUES('d','u','d','n',1,'{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO automation_settings(douyin_uid,schedule_first_minute,schedule_second_minute) VALUES('d',1410,30)`); err == nil {
		t.Fatal("accepted schedules only one hour apart across midnight")
	}
}
