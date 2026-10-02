package screenshot

import (
	"errors"
	"os"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func TestDatabaseOwnershipAndExpiry(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash)
      VALUES('owner-a','1','user','s','h'),('owner-b','2','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	store := Store{DB: db, Root: t.TempDir(), Retention: time.Hour}
	id, err := store.Save("owner-a", []byte("png"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open("owner-b", id); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("another owner read screenshot: %v", err)
	}
	if _, err = db.Exec("UPDATE error_screenshots SET expires_at=? WHERE id=?", time.Now().Add(-time.Minute).UnixMilli(), id); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open("owner-a", id); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired screenshot is readable: %v", err)
	}
	if err = store.CleanupExpired(time.Now()); err != nil {
		t.Fatal(err)
	}
	var deleted int64
	if err = db.QueryRow("SELECT deleted_at FROM error_screenshots WHERE id=?", id).Scan(&deleted); err != nil || deleted == 0 {
		t.Fatalf("screenshot metadata was not retained as deleted: %d %v", deleted, err)
	}
}

func TestRunScreenshotRequiresCurrentlyBoundDouyinAccount(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash)
	  VALUES('owner','1','user','s','h'),('new-owner','2','user','s','h')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state)
      VALUES('douyin','owner','douyin','昵称',1,'{}')`)
	if err != nil {
		t.Fatal(err)
	}
	store := Store{DB: db, Root: t.TempDir(), Retention: time.Hour}
	id, err := store.Save("owner", []byte("png"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at)
      VALUES('run','owner','douyin','send','test','completed','{}',?)`, time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO automation_errors(run_id,code,phase,message,retryable,occurred_at,screenshot_id)
      VALUES('run','send_failed','send','失败',0,?,?)`, time.Now().UnixMilli(), id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open("owner", id); err != nil {
		t.Fatalf("active account screenshot unavailable: %v", err)
	}
	if _, err = db.Exec("UPDATE douyin_accounts SET active=0 WHERE uid='douyin'"); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open("owner", id); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unbound account screenshot remains readable: %v", err)
	}
	if _, err = db.Exec("UPDATE douyin_accounts SET active=1 WHERE uid='douyin'"); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open("owner", id); err != nil {
		t.Fatalf("rebound account screenshot unavailable: %v", err)
	}
	if _, err = db.Exec("UPDATE douyin_accounts SET owner_user_id='new-owner' WHERE uid='douyin'"); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open("owner", id); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("previous owner retained transferred screenshot: %v", err)
	}
	if _, err = store.Open("new-owner", id); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new owner read a previous binding period's screenshot: %v", err)
	}
}
