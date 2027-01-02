package sqlite

import (
	"context"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
)

func TestAdminAssistancePreservesOwnerAndAuditsChanges(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('admin','100000','admin','s','h'),('owner','100001','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	repo := Repository{DB: db, SharedDir: t.TempDir()}
	if err = repo.Save(domain.WithOwner(context.Background(), "owner"), domain.Identity{UID: "dy", DouyinID: "123", Nickname: "测试"}, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	service := application.NewAccountService(repo)
	account, err := repo.AdminAccount("admin", "dy")
	if err != nil || account.OwnerPlatformAccount != "100001" || account.ManagementOrder < 1 || account.CreatedAt.IsZero() {
		t.Fatalf("admin account metadata: %+v %v", account, err)
	}
	if _, err = service.AdminSaveSettings("owner", "dy", "hello", false, "none", "text", "", []string{"10:00"}); err == nil {
		t.Fatal("non-admin wrote settings")
	}
	if _, err = service.AdminSaveSettings("admin", "dy", "hello", false, "none", "text", "", []string{"23:30", "00:30"}); err == nil {
		t.Fatal("invalid circular interval accepted")
	}
	if _, err = service.AdminSaveSettings("admin", "dy", "hello", true, "full", "text", "", []string{"10:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err = service.AdminAutomatic("admin", "dy", true); err != nil {
		t.Fatal(err)
	}
	var owner string
	var count int
	if err = db.QueryRow(`SELECT owner_user_id FROM douyin_accounts WHERE uid='dy'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM admin_audit_log WHERE target_user_id='owner' AND douyin_uid='dy'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if owner != "owner" || count != 2 {
		t.Fatalf("owner=%s audits=%d", owner, count)
	}
	if _, err = db.Exec(`CREATE TRIGGER reject_assistance_audit BEFORE INSERT ON admin_audit_log BEGIN SELECT RAISE(ABORT,'audit unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err = service.AdminSaveSettings("admin", "dy", "must rollback", false, "none", "text", "", []string{"12:00"}); err == nil {
		t.Fatal("write succeeded without audit")
	}
	settings, err := repo.GetAutomationSettings("owner", "dy")
	if err != nil || settings.MessageText != "hello" {
		t.Fatalf("non-atomic audit %v %v", settings, err)
	}
}

func TestAdminAccountSearchUsesContainsAndRanksExactFirst(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
	  ('admin','100000','admin','s','h'),('owner','100001','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO package_entitlements(owner_user_id,source,tier_code,validity_type,duration_days,starts_at,expires_at,created_at)
	  VALUES('owner','admin_grant','member','duration',30,0,4102444800000,0)`); err != nil {
		t.Fatal(err)
	}
	repo := Repository{DB: db, SharedDir: t.TempDir()}
	ctx := domain.WithOwner(context.Background(), "owner")
	if err = repo.Save(ctx, domain.Identity{UID: "contains", DouyinID: "35119", Nickname: "包含结果"}, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if err = repo.Save(ctx, domain.Identity{UID: "exact", DouyinID: "511", Nickname: "精确结果"}, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	page, err := repo.ListAll("admin", domain.AccountFilter{Query: "511", Limit: 20})
	if err != nil || page.Total != 2 || len(page.Accounts) != 2 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	if page.Accounts[0].Identity.DouyinID != "511" || page.Accounts[1].Identity.DouyinID != "35119" {
		t.Fatalf("unexpected relevance order: %+v", page.Accounts)
	}
}
