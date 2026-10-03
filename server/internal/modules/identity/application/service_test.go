package application

import (
	"errors"
	"sparkpilot/server/internal/modules/identity/domain"
	"testing"
)

type memoryRepo struct {
	users []domain.Credential
}

func (r *memoryRepo) Load() ([]domain.Credential, error) { return r.users, nil }

func TestServiceDoesNotCreateDevelopmentAccounts(t *testing.T) {
	repo := &memoryRepo{}
	s, err := New(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.users) != 0 || len(s.users) != 0 {
		t.Fatal("development accounts were created")
	}
}

func TestLocalTestLoginRequiresExplicitAllowlistAndActiveAccount(t *testing.T) {
	repo := &memoryRepo{users: []domain.Credential{
		{User: domain.User{ID: "admin", Account: "100003", Role: "admin", Status: "active", LifecycleNo: 3}},
		{User: domain.User{ID: "cancelled", Account: "100000", Role: "user", Status: "cancelled", LifecycleNo: 1}},
	}}
	service, err := New(repo)
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{"100003": true, "100000": true}
	if _, user, err := service.LoginLocalTest("100003", allowed); err != nil || user.Role != "admin" {
		t.Fatalf("active allowlisted administrator could not log in: user=%+v err=%v", user, err)
	}
	if _, _, err := service.LoginLocalTest("100000", allowed); !errors.Is(err, ErrLocalTestLogin) {
		t.Fatalf("cancelled local account login error=%v", err)
	}
	if _, _, err := service.LoginLocalTest("100004", allowed); !errors.Is(err, ErrLocalTestLogin) {
		t.Fatalf("non-allowlisted local account login error=%v", err)
	}
}
