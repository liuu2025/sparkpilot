package sqlite

import (
	"sparkpilot/server/internal/modules/identity/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func TestDisableUserRevokesAccessAndCancelsOnlyQueuedWork(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('admin','100000','admin','s','h')`,
		`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('user','100001','user','s','h')`,
		`INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES('user',1,42,1)`,
		`INSERT INTO platform_sessions(token_hash,user_id,expires_at) VALUES('token','user',9999999999999)`,
		`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,automatic_sending_enabled,storage_state) VALUES('d','user','123','nick',1,1,'{}')`,
		`INSERT INTO automation_settings(douyin_uid,message_text,schedule_first_minute) VALUES('d','hello',60)`,
		`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,status) VALUES('user','d','test',1,'queued')`,
		`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,status) VALUES('user','d','test',2,'running')`,
	} {
		if _, err = db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	repository := Repository{DB: db}
	if err = repository.SetUserStatus("admin", "100001", "disabled", "test", time.Now()); err != nil {
		t.Fatal(err)
	}
	var status string
	var sessions, automatic, queued, running, audits int
	if err = db.QueryRow("SELECT status FROM platform_users WHERE id='user'").Scan(&status); err != nil {
		t.Fatal(err)
	}
	_ = db.QueryRow("SELECT COUNT(*) FROM platform_sessions WHERE user_id='user'").Scan(&sessions)
	_ = db.QueryRow("SELECT automatic_sending_enabled FROM douyin_accounts WHERE uid='d'").Scan(&automatic)
	_ = db.QueryRow("SELECT COUNT(*) FROM execution_queue WHERE owner_user_id='user' AND status='cancelled'").Scan(&queued)
	_ = db.QueryRow("SELECT COUNT(*) FROM execution_queue WHERE owner_user_id='user' AND status='running'").Scan(&running)
	_ = db.QueryRow("SELECT COUNT(*) FROM admin_audit_log WHERE action='set_platform_user_status'").Scan(&audits)
	if status != "disabled" || sessions != 0 || automatic != 0 || queued != 1 || running != 1 || audits != 1 {
		t.Fatalf("unexpected disable result: status=%s sessions=%d automatic=%d queued=%d running=%d audits=%d", status, sessions, automatic, queued, running, audits)
	}
	page, err := repository.ListUsers("admin", domain.UserFilter{Status: "disabled", Limit: 20})
	if err != nil || page.Total != 1 || len(page.Users) != 1 || page.Users[0].Account != "100001" || page.Users[0].PermanentQuota != 42 {
		t.Fatalf("unexpected admin list: %#v %v", page, err)
	}
}
