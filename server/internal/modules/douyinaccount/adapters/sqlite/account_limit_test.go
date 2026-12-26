package sqlite

import (
	"context"
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
)

func TestEveryPlatformAccountHasTwoActiveDouyinSlots(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
      ('user','100001','user','s','h'),('admin','100000','admin','s','h')`)
	if err != nil {
		t.Fatal(err)
	}
	repository := Repository{DB: db, SharedDir: t.TempDir()}
	save := func(owner, uid string) error {
		return repository.Save(domain.WithOwner(context.Background(), owner), domain.Identity{UID: uid, DouyinID: uid, Nickname: uid}, []byte(`{}`))
	}
	// Free tier allows 1 slot by default.
	if err = save("user", "u1"); err != nil {
		t.Fatal(err)
	}
	if err = save("user", "u2"); !errors.Is(err, application.ErrAccountLimit) {
		t.Fatalf("free second active account error=%v", err)
	}
	// Grant member entitlement -> unlocks 2 slots.
	if _, err = db.Exec(`INSERT INTO package_entitlements(owner_user_id,source,tier_code,validity_type,duration_days,starts_at,expires_at,created_at)
	  VALUES('user','admin_grant','member','duration',30,0,4102444800000,0)`); err != nil {
		t.Fatal(err)
	}
	if err = save("user", "u2"); err != nil {
		t.Fatal(err)
	}
	if err = save("user", "u3"); !errors.Is(err, application.ErrAccountLimit) {
		t.Fatalf("member third active account error=%v", err)
	}
	if err = repository.Remove("user", "u1"); err != nil {
		t.Fatal(err)
	}
	if err = save("user", "u3"); err != nil {
		t.Fatalf("released slot was not reusable: %v", err)
	}
	// Dynamically add a custom high-tier plan (5 slots) and grant it -> unlocks 5 slots.
	if _, err = db.Exec(`INSERT INTO plan_tier_configs(tier_code,display_name,daily_target_limit,daily_scheduled_runs,max_douyin_accounts,queue_priority,is_default,enabled,sort_order)
	  VALUES('svip','超级会员',100,2,5,90,0,1,20)`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO package_entitlements(owner_user_id,source,tier_code,validity_type,duration_days,starts_at,expires_at,created_at)
	  VALUES('user','admin_grant','svip','duration',30,0,4102444800000,0)`); err != nil {
		t.Fatal(err)
	}
	for _, uid := range []string{"u4", "u5", "u6"} {
		if err = save("user", uid); err != nil {
			t.Fatalf("svip uid=%s: %v", uid, err)
		}
	}
	if err = save("user", "u7"); !errors.Is(err, application.ErrAccountLimit) {
		t.Fatalf("svip sixth active account error=%v", err)
	}
	// Admin follows normal plan tier limits (default free tier allows 1 slot; granting member unlocks 2).
	if err = save("admin", "a1"); err != nil {
		t.Fatalf("admin uid=a1: %v", err)
	}
	if err = save("admin", "a2"); !errors.Is(err, application.ErrAccountLimit) {
		t.Fatalf("second free-tier admin account error=%v", err)
	}
	if _, err = db.Exec(`INSERT INTO package_entitlements(owner_user_id,source,tier_code,validity_type,duration_days,starts_at,expires_at,created_at)
	  VALUES('admin','admin_grant','member','duration',30,0,4102444800000,0)`); err != nil {
		t.Fatal(err)
	}
	if err = save("admin", "a2"); err != nil {
		t.Fatalf("member admin uid=a2: %v", err)
	}
	if err = save("admin", "a3"); !errors.Is(err, application.ErrAccountLimit) {
		t.Fatalf("third member-tier admin account error=%v", err)
	}
}
