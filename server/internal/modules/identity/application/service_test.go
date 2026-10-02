package application

import (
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
