package sqlite

import (
	"errors"
	"path/filepath"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
	"sparkpilot/server/internal/platform/database"
	"sparkpilot/server/internal/platform/hubsecret"
	"strings"
	"testing"
	"time"
)

type v2LoginStub struct {
	request, tag              string
	lostCreate, lostUniversal bool
	creates, consumes         int
	verified                  bool
}

func (f *v2LoginStub) CreateV2(_ int, request, tag string) (domain.HubCode, error) {
	if f.request != "" && (f.request != request || f.tag != tag) {
		return domain.HubCode{}, errors.New("request changed")
	}
	if f.request == "" {
		f.creates++
	}
	f.request = request
	f.tag = tag
	if f.lostCreate {
		f.lostCreate = false
		return domain.HubCode{}, errors.New("response lost")
	}
	return domain.HubCode{Code: "012345", PollToken: "poll-secret", Project: "app", ExpiresAt: time.Now().Add(180 * time.Second).Unix(), RecoveryExpiresAt: time.Now().Add(900 * time.Second).Unix()}, nil
}
func (f *v2LoginStub) CheckV2(token, tag string) (domain.HubCheck, error) {
	if token != "poll-secret" || tag != f.tag {
		return domain.HubCheck{}, errors.New("wrong context")
	}
	return domain.HubCheck{Verified: f.verified, Subject: "openid-private", VerifiedAt: time.Now().Unix(), ResultExpiresAt: time.Now().Add(120 * time.Second).Unix()}, nil
}
func (f *v2LoginStub) VerifyUniversalV2(code, request, tag string) (domain.HubCheck, error) {
	if f.request != "" && (request != f.request || tag != f.tag) {
		return domain.HubCheck{}, errors.New("request changed")
	}
	if f.request == "" {
		f.consumes++
	}
	f.request = request
	f.tag = tag
	if f.lostUniversal {
		f.lostUniversal = false
		return domain.HubCheck{}, errors.New("response lost")
	}
	return domain.HubCheck{Verified: true, Subject: "openid-private", VerifiedAt: time.Now().Unix(), ResultExpiresAt: time.Now().Add(300 * time.Second).Unix()}, nil
}
func newDurableLogin(t *testing.T, f *v2LoginStub) (*application.DurableWechatService, LoginStore) {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	box, err := hubsecret.Open(filepath.Join(dir, "hub.key"))
	if err != nil {
		t.Fatal(err)
	}
	store := LoginStore{DB: db, Box: box}
	identity, err := application.New(Repository{DB: db})
	if err != nil {
		t.Fatal(err)
	}
	return &application.DurableWechatService{Hub: f, Store: store, Identity: identity, Project: "app"}, store
}
func resetLoginRetry(t *testing.T, s LoginStore, id string) {
	t.Helper()
	a, err := s.LoadLogin(id)
	if err != nil {
		t.Fatal(err)
	}
	a.NextRetryAt = 0
	payload, err := s.encode(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(`UPDATE hub_login_attempts SET payload=?,lease_until=0 WHERE id=?`, payload, id); err != nil {
		t.Fatal(err)
	}
}
func TestDurableCreateResponseLossAndBackendRestart(t *testing.T) {
	f := &v2LoginStub{lostCreate: true, verified: true}
	service, store := newDurableLogin(t, f)
	first, err := service.Start(domain.PurposeLogin, "", "browser-a")
	if err != nil || first.ID == "" {
		t.Fatalf("start=%+v err=%v", first, err)
	}
	resetLoginRetry(t, store, first.ID)
	identity, err := application.New(Repository{DB: store.DB})
	if err != nil {
		t.Fatal(err)
	}
	restarted := &application.DurableWechatService{Hub: f, Store: store, Identity: identity, Project: "app"}
	got, _, err := restarted.Check(first.ID, "", "browser-a")
	if err != nil || got.Code != "012345" || f.creates != 1 {
		t.Fatalf("create recovery=%+v creates=%d err=%v", got, f.creates, err)
	}
	// Even after the displayed waiting deadline, the successful hub result is
	// queried before declaring the attempt expired.
	a, _ := store.LoadLogin(first.ID)
	a.ExpiresAt = time.Now().Add(-time.Second).Unix()
	payload, _ := store.encode(a)
	_, _ = store.DB.Exec(`UPDATE hub_login_attempts SET payload=? WHERE id=?`, payload, a.ID)
	got, token, err := restarted.Check(first.ID, "", "browser-a")
	if err != nil || got.Status != "verified" || token == "" {
		t.Fatalf("login=%+v token=%t err=%v", got, token != "", err)
	}
	if _, _, err = restarted.Check(first.ID, "", "browser-b"); !errors.Is(err, application.ErrAttemptBrowserMismatch) {
		t.Fatalf("cross browser=%v", err)
	}
	_, again, err := restarted.Check(first.ID, "", "browser-a")
	if err != nil || again != token {
		t.Fatalf("session changed on replay: %v", err)
	}
	var sessions int
	_ = store.DB.QueryRow(`SELECT COUNT(*) FROM platform_sessions`).Scan(&sessions)
	if sessions != 1 {
		t.Fatalf("sessions=%d", sessions)
	}
	identity.Logout(token)
	if _, _, err = restarted.Check(first.ID, "", "browser-a"); !errors.Is(err, application.ErrAttemptNotFound) {
		t.Fatalf("revoked session restored: %v", err)
	}
	var stored string
	_ = store.DB.QueryRow(`SELECT payload FROM hub_login_attempts WHERE id=?`, first.ID).Scan(&stored)
	if strings.Contains(stored, "openid-private") || strings.Contains(stored, "poll-secret") || strings.Contains(stored, token) {
		t.Fatal("recovery secrets stored plaintext")
	}
}
func TestDurableUniversalResponseLossAndAtomicLocalSession(t *testing.T) {
	f := &v2LoginStub{lostUniversal: true}
	service, store := newDurableLogin(t, f)
	if _, _, _, err := service.LoginWithUniversalCode("012345", "browser-a"); err == nil {
		t.Fatal("expected uncertain result")
	}
	a, err := store.FindLogin("app", "browser-a", "universal", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	resetLoginRetry(t, store, a.ID)
	if _, err = store.DB.Exec(`CREATE TRIGGER fail_session BEFORE INSERT ON platform_sessions BEGIN SELECT RAISE(ABORT,'injected failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = service.LoginWithUniversalCode("012345", "browser-a"); err == nil {
		t.Fatal("expected local failure")
	}
	var users int
	_ = store.DB.QueryRow(`SELECT COUNT(*) FROM platform_users`).Scan(&users)
	if users != 0 {
		t.Fatal("registration escaped failed login transaction")
	}
	_, _ = store.DB.Exec(`DROP TRIGGER fail_session`)
	resetLoginRetry(t, store, a.ID)
	recovered, token, err := service.CurrentUniversal("browser-a")
	if err != nil || recovered.Status != "verified" || token == "" || f.consumes != 1 {
		t.Fatalf("recovered=%+v token=%t consumes=%d err=%v", recovered, token != "", f.consumes, err)
	}
	var sessions int
	_ = store.DB.QueryRow(`SELECT COUNT(*) FROM platform_sessions`).Scan(&sessions)
	if sessions != 1 {
		t.Fatalf("sessions=%d", sessions)
	}
}
