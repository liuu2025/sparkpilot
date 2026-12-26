package sqlite

import (
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
	"sparkpilot/server/internal/platform/database"
	"strings"
	"testing"
	"time"
)

func TestCancellationClosesLiveStateAndReregistrationStartsFreshLifecycle(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repository := Repository{DB: db}
	service, err := application.New(repository)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = service.RegisterVerified(domain.VerifiedRegistration{
		Provider: "wechat_mp", Subject: "openid-admin", Account: "200000",
	}); err != nil {
		t.Fatal(err)
	}
	user, created, err := service.RegisterVerified(domain.VerifiedRegistration{
		Provider: "wechat_mp", Subject: "openid-user", Account: "200001",
	})
	if err != nil || !created || user.Role != "user" || user.LifecycleNo != 1 {
		t.Fatalf("registration: user=%+v created=%v err=%v", user, created, err)
	}
	now := time.Now().UTC()
	if _, err = db.Exec(`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,
	  automatic_sending_enabled,storage_state) VALUES('douyin',?,'123','昵称',1,1,'secret')`, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO automation_settings(douyin_uid,message_text,schedule_first_minute)
	  VALUES('douyin','message',600)`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,status,message_text)
	  VALUES(?,'douyin','test',?,'queued','message')`, user.ID, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO package_entitlements(owner_user_id,source,validity_type,duration_days,starts_at,expires_at,created_at)
	  VALUES(?,'admin_grant','duration',7,?,?,?)`, user.ID, now.UnixMilli(), now.Add(7*24*time.Hour).UnixMilli(), now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err = service.CancelVerified(user.ID, "wechat_mp", "openid-user"); err != nil {
		t.Fatal(err)
	}
	var cancelled, active, enabled, stateLength, settings, queued, terminated int
	if err = db.QueryRow(`SELECT cancelled_at IS NOT NULL FROM platform_users WHERE id=?`, user.ID).Scan(&cancelled); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT active,automatic_sending_enabled,length(storage_state) FROM douyin_accounts WHERE uid='douyin'`).Scan(&active, &enabled, &stateLength); err != nil {
		t.Fatal(err)
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM automation_settings WHERE douyin_uid='douyin'`).Scan(&settings)
	_ = db.QueryRow(`SELECT COUNT(*) FROM execution_queue WHERE owner_user_id=? AND status='cancelled'`, user.ID).Scan(&queued)
	_ = db.QueryRow(`SELECT COUNT(*) FROM package_entitlements WHERE owner_user_id=? AND terminated_at IS NOT NULL`, user.ID).Scan(&terminated)
	if cancelled != 1 || active != 0 || enabled != 0 || stateLength != 0 || settings != 0 || queued != 1 || terminated != 1 {
		t.Fatalf("incomplete cancellation: cancelled=%d active=%d enabled=%d state=%d settings=%d queued=%d terminated=%d",
			cancelled, active, enabled, stateLength, settings, queued, terminated)
	}
	reactivated, registered, err := service.RegisterVerified(domain.VerifiedRegistration{Provider: "wechat_mp", Subject: "openid-user"})
	if err != nil || !registered || reactivated.ID != user.ID || reactivated.Account != user.Account || reactivated.LifecycleNo != 2 {
		t.Fatalf("reactivation: user=%+v registered=%v err=%v", reactivated, registered, err)
	}
	var activeBindings int
	_ = db.QueryRow(`SELECT COUNT(*) FROM douyin_bindings WHERE owner_user_id=? AND ended_at IS NULL`, user.ID).Scan(&activeBindings)
	if activeBindings != 0 {
		t.Fatal("reregistration restored a Douyin binding")
	}
}

func TestSoleAdministratorCannotCancel(t *testing.T) {
	db, _ := database.Open(t.TempDir() + "/app.sqlite")
	defer db.Close()
	repository := Repository{DB: db}
	service, _ := application.New(repository)
	admin, _, err := service.RegisterVerified(domain.VerifiedRegistration{Provider: "wechat_mp", Subject: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if len(admin.Account) != 4 || strings.ContainsAny(admin.Account, "04") {
		t.Fatalf("expected 4-digit account without 0/4, got %s", admin.Account)
	}
	for _, ch := range admin.Account {
		if ch < '1' || ch > '9' {
			t.Fatalf("expected numeric account, got %s", admin.Account)
		}
	}
	if err = service.CancelVerified(admin.ID, "wechat_mp", "admin"); err != application.ErrAdminCancellation {
		t.Fatalf("admin cancellation error=%v", err)
	}
}
