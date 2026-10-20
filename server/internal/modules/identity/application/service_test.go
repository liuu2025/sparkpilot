package application

import (
	"errors"
	"sparkpilot/server/internal/modules/identity/domain"
	"testing"
	"time"
)

type memoryRepo struct {
	users []domain.Credential
}

func (r *memoryRepo) Load() ([]domain.Credential, error) { return r.users, nil }

type storedSession struct {
	user    domain.User
	expires time.Time
}

type memorySessionRepo struct {
	users    []domain.Credential
	sessions map[string]storedSession
}

func (r *memorySessionRepo) Load() ([]domain.Credential, error) { return r.users, nil }
func (r *memorySessionRepo) SaveSession(token string, user domain.User, expires time.Time) error {
	if r.sessions == nil {
		r.sessions = map[string]storedSession{}
	}
	r.sessions[token] = storedSession{user: user, expires: expires}
	return nil
}
func (r *memorySessionRepo) LoadSession(token string) (domain.User, time.Time, error) {
	item, ok := r.sessions[token]
	if !ok {
		return domain.User{}, time.Time{}, errors.New("session not found")
	}
	return item.user, item.expires, nil
}
func (r *memorySessionRepo) DeleteSession(token string) error {
	delete(r.sessions, token)
	return nil
}
func (r *memorySessionRepo) DeleteExpiredSessions(now time.Time) error {
	for token, item := range r.sessions {
		if !now.Before(item.expires) {
			delete(r.sessions, token)
		}
	}
	return nil
}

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

func TestSessionUsesThreeDayIdleTimeoutAndRefreshesOnActivity(t *testing.T) {
	user := domain.User{ID: "user", Account: "100000", Role: "user", Status: "active", LifecycleNo: 1}
	repo := &memorySessionRepo{users: []domain.Credential{{User: user}}, sessions: map[string]storedSession{}}
	service, err := New(repo)
	if err != nil {
		t.Fatal(err)
	}
	beforeLogin := time.Now()
	token, _, err := service.LoginLocalTest(user.Account, map[string]bool{user.Account: true})
	if err != nil {
		t.Fatal(err)
	}
	created := repo.sessions[token]
	if created.expires.Before(beforeLogin.Add(SessionIdleTimeout)) || created.expires.After(time.Now().Add(SessionIdleTimeout)) {
		t.Fatalf("new session expiry=%s, expected a three-day idle timeout", created.expires)
	}

	repo.sessions[token] = storedSession{user: user, expires: time.Now().Add(time.Hour)}
	beforeRefresh := time.Now()
	refreshedUser, expires, ok := service.RefreshSession(token)
	if !ok || refreshedUser.ID != user.ID {
		t.Fatalf("session refresh failed: user=%+v ok=%v", refreshedUser, ok)
	}
	if expires.Before(beforeRefresh.Add(SessionIdleTimeout)) || expires.After(time.Now().Add(SessionIdleTimeout)) {
		t.Fatalf("refreshed session expiry=%s, expected a new three-day idle timeout", expires)
	}
	if !repo.sessions[token].expires.Equal(expires) {
		t.Fatal("refreshed expiry was not persisted")
	}
}

func TestExpiredSessionCannotBeRefreshed(t *testing.T) {
	user := domain.User{ID: "user", Account: "100000", Role: "user", Status: "active", LifecycleNo: 1}
	repo := &memorySessionRepo{
		users:    []domain.Credential{{User: user}},
		sessions: map[string]storedSession{"expired": {user: user, expires: time.Now().Add(-time.Minute)}},
	}
	service, err := New(repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := service.RefreshSession("expired"); ok {
		t.Fatal("expired session was refreshed")
	}
}
