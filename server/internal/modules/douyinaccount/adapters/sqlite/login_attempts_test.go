package sqlite

import (
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func TestLoginAttemptHistoryPersistsTerminalFailureForAdministrators(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
      ('owner','100001','user','s','h'),('admin','100000','admin','s','h')`); err != nil {
		t.Fatal(err)
	}
	repository := Repository{DB: db}
	created := time.Date(2026, 10, 4, 1, 2, 3, 0, time.UTC)
	expires := created.Add(5 * time.Minute)
	snapshot := domain.Snapshot{OwnerID: "owner", ID: "attempt-1", Status: domain.WaitingQR,
		Message: "等待扫码", CreatedAt: created, UpdatedAt: created, ExpiresAt: &expires}
	if err = repository.CreateLoginAttempt(snapshot); err != nil {
		t.Fatal(err)
	}
	snapshot.Status = domain.Failed
	snapshot.Message = "登录未完成"
	snapshot.UpdatedAt = created.Add(2 * time.Minute)
	snapshot.Error = &domain.ErrorRecord{Code: "login_failed", Phase: "identify", Message: "读取抖音登录状态失败"}
	if err = repository.UpdateLoginAttempt(snapshot); err != nil {
		t.Fatal(err)
	}

	page, err := repository.ListLoginAttempts("admin", domain.LoginAttemptFilter{OwnerAccount: "100001", Status: "failed", Limit: 20})
	if err != nil || page.Total != 1 || len(page.Attempts) != 1 {
		t.Fatalf("unexpected page=%+v err=%v", page, err)
	}
	item := page.Attempts[0]
	if item.ID != snapshot.ID || item.OwnerPlatformAccount != "100001" || item.Status != domain.Failed ||
		item.Error == nil || item.Error.Message != snapshot.Error.Message || !item.Error.OccurredAt.Equal(snapshot.UpdatedAt) ||
		item.FinishedAt == nil || !item.FinishedAt.Equal(snapshot.UpdatedAt) {
		t.Fatalf("unexpected attempt=%+v", item)
	}
}

func TestRecoverLoginAttemptsClosesInterruptedSessions(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash)
	  VALUES('owner','100001','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	repository := Repository{DB: db}
	now := time.Date(2026, 10, 4, 2, 0, 0, 0, time.UTC)
	if err = repository.CreateLoginAttempt(domain.Snapshot{OwnerID: "owner", ID: "active", Status: domain.WaitingSMS,
		Message: "等待短信验证码", CreatedAt: now.Add(-time.Minute), UpdatedAt: now.Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err = repository.RecoverLoginAttempts(now); err != nil {
		t.Fatal(err)
	}
	var status, message, code string
	var finished int64
	if err = db.QueryRow(`SELECT status,message,error_code,finished_at FROM douyin_login_attempts WHERE id='active'`).Scan(
		&status, &message, &code, &finished); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || message == "" || code != "login_environment_interrupted" || finished != now.UnixMilli() {
		t.Fatalf("unexpected recovered attempt status=%s message=%q code=%s finished=%d", status, message, code, finished)
	}
}
