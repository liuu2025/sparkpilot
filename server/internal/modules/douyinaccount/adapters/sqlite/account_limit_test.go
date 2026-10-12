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
	if err = save("user", "u1"); err != nil {
		t.Fatal(err)
	}
	if err = save("user", "u2"); err != nil {
		t.Fatal(err)
	}
	if err = save("user", "u3"); !errors.Is(err, application.ErrAccountLimit) {
		t.Fatalf("third active account error=%v", err)
	}
	if err = repository.Remove("user", "u1"); err != nil {
		t.Fatal(err)
	}
	if err = save("user", "u3"); err != nil {
		t.Fatalf("released slot was not reusable: %v", err)
	}
	for _, uid := range []string{"a1", "a2"} {
		if err = save("admin", uid); err != nil {
			t.Fatalf("admin uid=%s: %v", uid, err)
		}
	}
	if err = save("admin", "a3"); !errors.Is(err, application.ErrAccountLimit) {
		t.Fatalf("third active admin account error=%v", err)
	}
}
