package sqlite

import (
	"sparkpilot/server/internal/modules/sendtask/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func TestRunVisibilityFollowsCurrentBindingWithoutCrossOwnerLeak(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
      ('old','1','user','s','h'),('new','2','user','s','h')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state)
      VALUES('douyin','old','douyin','昵称',1,'{}')`)
	if err != nil {
		t.Fatal(err)
	}
	repository := RunRepository{DB: db}
	run := domain.Run{ID: "run", OwnerID: "old", DouyinUID: "douyin", Mode: "send", Source: "test",
		Status: domain.RunCompleted, CreatedAt: time.Now().UTC(), Targets: []domain.Target{}}
	if err = repository.Save(run); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.Get("old", "run"); err != nil {
		t.Fatalf("active owner cannot read run: %v", err)
	}
	if _, err = db.Exec("UPDATE douyin_accounts SET active=0 WHERE uid='douyin'"); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.Get("old", "run"); err == nil {
		t.Fatal("unbound run remained visible")
	}
	if _, err = db.Exec("UPDATE douyin_accounts SET owner_user_id='new',active=1 WHERE uid='douyin'"); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.Get("new", "run"); err == nil {
		t.Fatal("new owner received a previous binding period's history")
	}
	if _, err = repository.Get("old", "run"); err == nil {
		t.Fatal("previous owner retained account history after transfer")
	}
	if _, err = db.Exec("UPDATE douyin_accounts SET owner_user_id='old',active=1 WHERE uid='douyin'"); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.Get("old", "run"); err != nil {
		t.Fatalf("same owner did not regain history after rebinding: %v", err)
	}
}
