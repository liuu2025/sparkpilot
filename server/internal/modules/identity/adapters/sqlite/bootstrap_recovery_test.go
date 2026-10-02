package sqlite

import (
	"errors"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func newIdentityService(t *testing.T) (*application.Service, Repository) {
	t.Helper()
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	repository := Repository{DB: db}
	service, err := application.New(repository)
	if err != nil {
		t.Fatal(err)
	}
	return service, repository
}

func TestFirstVerifiedRegistrationBecomesSoleAdministrator(t *testing.T) {
	service, repository := newIdentityService(t)
	firstInput := domain.VerifiedRegistration{Provider: "wechat_mp", Subject: "openid-a", Account: "200001"}
	first, created, err := service.RegisterVerified(firstInput)
	if err != nil || !created || first.Role != "admin" {
		t.Fatalf("first registration: user=%+v created=%v err=%v", first, created, err)
	}
	second, created, err := service.RegisterVerified(domain.VerifiedRegistration{Provider: "wechat_mp", Subject: "openid-b", Account: "200002"})
	if err != nil || !created || second.Role != "user" {
		t.Fatalf("second registration: user=%+v created=%v err=%v", second, created, err)
	}
	again, created, err := service.RegisterVerified(firstInput)
	if err != nil || created || again.ID != first.ID || again.Role != "admin" {
		t.Fatalf("idempotent registration: user=%+v created=%v err=%v", again, created, err)
	}
	if _, _, err = service.RegisterVerified(domain.VerifiedRegistration{Provider: "wechat_mp", Subject: "openid-c", Account: "200002"}); !errors.Is(err, application.ErrAccountExists) {
		t.Fatalf("duplicate account error=%v", err)
	}
	var admins, completed int
	var adminID string
	if err = repository.DB.QueryRow("SELECT COUNT(*) FROM platform_users WHERE role='admin'").Scan(&admins); err != nil {
		t.Fatal(err)
	}
	if err = repository.DB.QueryRow("SELECT admin_bootstrap_completed,admin_user_id FROM identity_bootstrap WHERE id=1").Scan(&completed, &adminID); err != nil {
		t.Fatal(err)
	}
	if admins != 1 || completed != 1 || adminID != first.ID {
		t.Fatalf("admins=%d completed=%d adminID=%s", admins, completed, adminID)
	}
}

func TestRecoveryTokenIsSingleUseAndCreatesFreshSession(t *testing.T) {
	service, _ := newIdentityService(t)
	admin, _, err := service.RegisterVerified(domain.VerifiedRegistration{Provider: "wechat_mp", Subject: "openid-a", Account: "200001"})
	if err != nil {
		t.Fatal(err)
	}
	token, tokenUser, expires, err := service.CreateAdminRecoveryToken(10 * time.Minute)
	if err != nil || tokenUser.ID != admin.ID || time.Until(expires) <= 0 {
		t.Fatalf("create recovery token: user=%+v expires=%v err=%v", tokenUser, expires, err)
	}
	sessionToken, recovered, err := service.ConsumeAdminRecoveryToken(token)
	if err != nil || recovered.ID != admin.ID {
		t.Fatalf("consume recovery token: user=%+v err=%v", recovered, err)
	}
	if current, ok := service.Authenticate(sessionToken); !ok || current.Role != "admin" {
		t.Fatalf("recovery session missing: user=%+v ok=%v", current, ok)
	}
	if _, _, err = service.ConsumeAdminRecoveryToken(token); !errors.Is(err, application.ErrRecoveryInvalid) {
		t.Fatalf("recovery token reused: %v", err)
	}
}

func TestAdministratorTransferRequiresVerifiedActiveAccountAndRevokesSessions(t *testing.T) {
	service, repository := newIdentityService(t)
	oldAdmin, _, err := service.RegisterVerified(domain.VerifiedRegistration{Provider: "wechat_mp", Subject: "openid-a", Account: "200001"})
	if err != nil {
		t.Fatal(err)
	}
	newAdmin, _, err := service.RegisterVerified(domain.VerifiedRegistration{Provider: "wechat_mp", Subject: "openid-b", Account: "200002"})
	if err != nil {
		t.Fatal(err)
	}
	if err = repository.SaveSession("old-session", oldAdmin, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err = repository.SaveSession("new-session", newAdmin, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err = service.TransferAdministrator(newAdmin.Account); err != nil {
		t.Fatal(err)
	}
	if _, ok := service.Authenticate("old-session"); ok {
		t.Fatal("previous administrator session survived transfer")
	}
	if _, ok := service.Authenticate("new-session"); ok {
		t.Fatal("target account session survived transfer")
	}
	var oldRole, newRole, bootstrapID string
	if err = repository.DB.QueryRow("SELECT role FROM platform_users WHERE id=?", oldAdmin.ID).Scan(&oldRole); err != nil {
		t.Fatal(err)
	}
	if err = repository.DB.QueryRow("SELECT role FROM platform_users WHERE id=?", newAdmin.ID).Scan(&newRole); err != nil {
		t.Fatal(err)
	}
	if err = repository.DB.QueryRow("SELECT admin_user_id FROM identity_bootstrap WHERE id=1").Scan(&bootstrapID); err != nil {
		t.Fatal(err)
	}
	if oldRole != "user" || newRole != "admin" || bootstrapID != newAdmin.ID {
		t.Fatalf("oldRole=%s newRole=%s bootstrapID=%s", oldRole, newRole, bootstrapID)
	}
	if err = service.TransferAdministrator("missing"); !errors.Is(err, application.ErrUserNotFound) {
		t.Fatalf("missing account transfer error=%v", err)
	}
}
