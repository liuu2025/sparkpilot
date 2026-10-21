package sqlite

import (
	"context"
	"path/filepath"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func TestMaintenanceOnlyCountsSuccessfulSavedLoginOnce(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('owner','100001','user','s','h'),('other','100002','user','s','h')`)
	if err != nil {
		t.Fatal(err)
	}
	repo := Repository{DB: db, SharedDir: t.TempDir()}
	identity := domain.Identity{UID: "uid", DouyinID: "123", Nickname: "test"}
	ctx := domain.WithOwner(context.Background(), "owner")
	start := time.Date(2026, 10, 21, 2, 0, 0, 0, time.UTC)
	complete := func(id string, at time.Time, status domain.Status) domain.Snapshot {
		s := domain.Snapshot{ID: id, OwnerID: "owner", Status: domain.WaitingQR, Identity: &identity, CreatedAt: at, UpdatedAt: at, ExpectedUID: "uid"}
		if err := repo.CreateLoginAttempt(s); err != nil {
			t.Fatal(err)
		}
		s.Status = status
		if err := repo.UpdateLoginAttempt(s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	// Merely creating or failing a login does not create a successful-login clock.
	complete("failed-before-save", start, domain.Failed)
	if err = repo.Save(ctx, identity, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if v, err := repo.LoginMaintenance("owner", "uid", start); err != nil || v != nil {
		t.Fatalf("save without completed flow=%+v err=%v", v, err)
	}
	first := complete("initial", start, domain.LoggedIn)
	if v, err := repo.LoginMaintenance("owner", "uid", start); err != nil || v.State != "suggested" || v.Stage != "first" {
		t.Fatalf("initial=%+v err=%v", v, err)
	}
	first.UpdatedAt = start.Add(2 * time.Hour)
	if err = repo.UpdateLoginAttempt(first); err != nil {
		t.Fatal(err)
	}
	complete("cancelled", start.Add(3*time.Hour), domain.Cancelled)
	if err = repo.SaveCredentialResult("owner", "uid", automationdomain.CredentialResult{Status: "valid", CheckedAt: start.Add(4 * time.Hour), LastValidAt: &first.UpdatedAt}); err != nil {
		t.Fatal(err)
	}
	if v, err := repo.LoginMaintenance("owner", "uid", start.Add(4*time.Hour)); err != nil || v.State != "suggested" || !v.LastLoginAt.Equal(start) {
		t.Fatalf("non-login altered clock=%+v err=%v", v, err)
	}
	complete("relogin", start.Add(5*time.Hour), domain.LoggedIn)
	if v, err := repo.LoginMaintenance("owner", "uid", start.Add(6*time.Hour)); err != nil || v.State != "completed" || v.DueAt != nil {
		t.Fatalf("completion=%+v err=%v", v, err)
	}
	if v, err := repo.LoginMaintenance("owner", "uid", start.Add(24*time.Hour)); err != nil || v.Stage != "second" || v.State != "suggested" {
		t.Fatalf("time transition=%+v err=%v", v, err)
	}
	if v, err := repo.LoginMaintenance("other", "uid", start); err != nil || v != nil {
		t.Fatalf("cross owner=%+v err=%v", v, err)
	}
	// Transferring creates a new binding and cannot inherit completion from another owner.
	if err = repo.Save(domain.WithOwner(context.Background(), "other"), identity, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if v, err := repo.LoginMaintenance("other", "uid", start); err != nil || v != nil {
		t.Fatalf("inherited=%+v err=%v", v, err)
	}
}
