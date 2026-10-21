package application

import (
	"context"
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"sync/atomic"
	"testing"
	"time"
)

type fakeBrowser struct {
	observation  domain.Observation
	observations []domain.Observation
	observed     atomic.Int32
}

func (f *fakeBrowser) Open(context.Context) error { return nil }
func (f *fakeBrowser) Observe(context.Context) (domain.Observation, error) {
	if len(f.observations) == 0 {
		return f.observation, nil
	}
	index := int(f.observed.Add(1)) - 1
	if index >= len(f.observations) {
		index = len(f.observations) - 1
	}
	return f.observations[index], nil
}
func (f *fakeBrowser) Act(context.Context, domain.Action) error { return nil }
func (f *fakeBrowser) Export(context.Context) ([]byte, error) {
	return []byte(`{"cookies":[],"origins":[]}`), nil
}
func (f *fakeBrowser) Close() {}

type fakeRepository struct{ saved atomic.Int32 }

type failedConfirmationRepository struct{ fakeRepository }

func (*failedConfirmationRepository) CreateLoginAttempt(domain.Snapshot) error { return nil }
func (*failedConfirmationRepository) UpdateLoginAttempt(domain.Snapshot) error {
	return errors.New("storage unavailable")
}
func (*failedConfirmationRepository) RecoverLoginAttempts(time.Time) error { return nil }
func (*failedConfirmationRepository) ListLoginAttempts(string, domain.LoginAttemptFilter) (domain.LoginAttemptPage, error) {
	return domain.LoginAttemptPage{}, nil
}

func TestAdvisoryBookkeepingFailureDoesNotBlockSuccessfulLogin(t *testing.T) {
	repo := &failedConfirmationRepository{}
	s := New(func(LoginRuntime) Browser { return &fakeBrowser{} }, &fakeRuntimePool{}, repo, Config{})
	item := &session{snapshot: domain.Snapshot{ID: "test", OwnerID: "owner"}}
	err := s.finalize(context.Background(), item, &fakeBrowser{}, domain.Identity{UID: "uid", DouyinID: "123", Nickname: "test"}, time.Now().Add(time.Minute))
	if err != nil || item.snapshot.Status != domain.LoggedIn || repo.saved.Load() != 1 {
		t.Fatal("advisory bookkeeping failure blocked successful login")
	}
}

func TestTargetedReloginRejectsDifferentUIDBeforeSaving(t *testing.T) {
	repo := &fakeRepository{}
	s := New(func(LoginRuntime) Browser { return &fakeBrowser{} }, &fakeRuntimePool{}, repo, Config{})
	item := &session{snapshot: domain.Snapshot{ID: "test", OwnerID: "owner"}}
	err := s.finalize(domain.WithExpectedUID(context.Background(), "expected"), item, &fakeBrowser{}, domain.Identity{UID: "wrong", DouyinID: "wrong", Nickname: "wrong"}, time.Now().Add(time.Minute))
	if err == nil || repo.saved.Load() != 0 || item.snapshot.Status == domain.LoggedIn {
		t.Fatal("wrong account saved during targeted relogin")
	}
}

func (f *fakeRepository) Save(context.Context, domain.Identity, []byte) error {
	f.saved.Add(1)
	return nil
}

type fakeRuntimePool struct{ released atomic.Int32 }

func (p *fakeRuntimePool) Acquire(context.Context, string) (LoginRuntime, error) {
	return LoginRuntime{Release: func() { p.released.Add(1) }}, nil
}

func awaitTerminal(t *testing.T, s *Service, id string) domain.Snapshot {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		snapshot, _, _ := s.Get(id)
		if snapshot.Status.Terminal() {
			return snapshot
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("session did not terminate")
	return domain.Snapshot{}
}

func TestCredentialsWaitForChatAndSavePromptToSettle(t *testing.T) {
	identity := domain.Identity{UID: "u1", DouyinID: "account1", Nickname: "name"}
	b := &fakeBrowser{observations: []domain.Observation{
		{Status: domain.WaitingQR, QR: []byte("qr")},
		{Status: domain.Identifying, Identity: identity},
		{Status: domain.Identifying, Identity: identity},
		{Status: domain.Identifying, Identity: identity, SavePromptVisible: true},
		{Status: domain.Identifying, Identity: identity, ChatReady: true, ConversationCount: 1, FirstConversationID: "conversation-1"},
	}}
	repo := &fakeRepository{}
	s := New(func(LoginRuntime) Browser { return b }, &fakeRuntimePool{}, repo, Config{
		PollInterval: 10 * time.Millisecond, PostLoginStableFor: 15 * time.Millisecond,
	})
	defer s.Close()
	session, err := s.Start()
	if err != nil {
		t.Fatal(err)
	}
	result := awaitTerminal(t, s, session.ID)
	if result.Status != domain.LoggedIn || repo.saved.Load() != 1 {
		t.Fatalf("stable credentials were not saved: %+v", result)
	}
}

func TestMissingIdentityWaitsAndCanBeCancelled(t *testing.T) {
	b := &fakeBrowser{observations: []domain.Observation{
		{Status: domain.WaitingQR, QR: []byte("qr")},
		{Status: domain.Identifying},
	}}
	repo := &fakeRepository{}
	pool := &fakeRuntimePool{}
	s := New(func(LoginRuntime) Browser { return b }, pool, repo, Config{PollInterval: 10 * time.Millisecond})
	defer s.Close()
	session, _ := s.Start()
	if _, err := s.Start(); err != nil {
		t.Fatal("parallel login allowed")
	}
	if err := s.Submit(session.ID, domain.Action{Kind: "submit_sms", Code: "123456"}); !errors.Is(err, ErrState) {
		t.Fatal("SMS accepted outside verification")
	}
	time.Sleep(1100 * time.Millisecond)
	current, _, _ := s.Get(session.ID)
	if current.Status.Terminal() {
		t.Fatal("missing identity treated as definitive logout")
	}
	_ = s.Submit(session.ID, domain.Action{Kind: "cancel"})
	current = awaitTerminal(t, s, session.ID)
	if current.Status != domain.Cancelled || repo.saved.Load() != 0 {
		t.Fatal("cancelled session saved credentials")
	}
}

func TestLoginCapacityIsHardLimitedToOneAndOwnerResume(t *testing.T) {
	browsers := make(chan *fakeBrowser, 1)
	browsers <- &fakeBrowser{observation: domain.Observation{Status: domain.WaitingQR}}
	pool := &fakeRuntimePool{}
	s := New(func(LoginRuntime) Browser { return <-browsers }, pool, &fakeRepository{}, Config{MaxConcurrent: 2, PollInterval: 10 * time.Millisecond})
	defer s.Close()
	first, err := s.Start("owner-a")
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := s.Start("owner-a")
	if err != nil || resumed.ID != first.ID {
		t.Fatal("owner session was not resumed")
	}
	if _, err = s.Start("owner-b"); !errors.Is(err, ErrCapacity) {
		t.Fatal("second owner exceeded login capacity")
	}
	_ = s.Submit(first.ID, domain.Action{Kind: "cancel"})
	_ = awaitTerminal(t, s, first.ID)
}

func TestLoginWindowExpiresAfterQRCodeBecomesAvailable(t *testing.T) {
	browser := &fakeBrowser{observation: domain.Observation{Status: domain.WaitingQR, QR: []byte("qr")}}
	pool := &fakeRuntimePool{}
	s := New(func(LoginRuntime) Browser { return browser }, pool, &fakeRepository{}, Config{LoginTimeout: 30 * time.Millisecond, PollInterval: 5 * time.Millisecond})
	defer s.Close()
	session, err := s.Start("owner")
	if err != nil {
		t.Fatal(err)
	}
	result := awaitTerminal(t, s, session.ID)
	if result.Status != domain.Expired || result.ExpiresAt == nil {
		t.Fatalf("unexpected timeout result: %+v", result)
	}
	deadline := time.Now().Add(time.Second)
	for pool.released.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if pool.released.Load() != 1 {
		t.Fatal("expired login runtime was not released")
	}
}

func TestLoginIdentifiesAccountOnAlreadyOpenChatPage(t *testing.T) {
	identity := domain.Identity{UID: "u1", DouyinID: "account1", Nickname: "name"}
	browser := &fakeBrowser{observations: []domain.Observation{
		{Status: domain.WaitingQR, QR: []byte("qr")},
		{Status: domain.Identifying},
		{Status: domain.Identifying, Identity: identity, ChatReady: true},
		{Status: domain.Identifying, Identity: identity, ChatReady: true},
		{Status: domain.Identifying, Identity: identity, ChatReady: true},
	}}
	s := New(func(LoginRuntime) Browser { return browser }, &fakeRuntimePool{}, &fakeRepository{}, Config{PollInterval: 5 * time.Millisecond, PostLoginStableFor: 10 * time.Millisecond})
	defer s.Close()
	session, err := s.Start("owner")
	if err != nil {
		t.Fatal(err)
	}
	result := awaitTerminal(t, s, session.ID)
	if result.Status != domain.LoggedIn {
		t.Fatal("account was not identified on the chat page")
	}
}

func TestLoginWindowDoesNotStartBeforeQRCodeIsAvailable(t *testing.T) {
	browser := &fakeBrowser{observation: domain.Observation{Status: domain.WaitingQR}}
	s := New(func(LoginRuntime) Browser { return browser }, &fakeRuntimePool{}, &fakeRepository{}, Config{
		StartupTimeout: 200 * time.Millisecond,
		LoginTimeout:   20 * time.Millisecond,
		PollInterval:   5 * time.Millisecond,
	})
	defer s.Close()
	session, err := s.Start("owner")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	current, _, err := s.Get(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Status.Terminal() || current.ExpiresAt != nil {
		t.Fatalf("login timer started before a QR code was available: %+v", current)
	}
	if err = s.Submit(session.ID, domain.Action{Kind: "cancel"}); err != nil {
		t.Fatal(err)
	}
	if result := awaitTerminal(t, s, session.ID); result.Status != domain.Cancelled {
		t.Fatalf("unexpected terminal status: %s", result.Status)
	}
}

func TestTransientQRCodeReadFailureKeepsLastValidQRCode(t *testing.T) {
	s := &Service{config: Config{LoginTimeout: time.Minute}}
	item := &session{snapshot: domain.Snapshot{Status: domain.WaitingQR}}
	now := time.Now().UTC()
	expires := s.recordQRCode(item, []byte("valid-qr"), now)
	version := item.snapshot.QRVersion

	retainedExpiry := s.recordQRCode(item, nil, now.Add(time.Second))
	if string(item.qr) != "valid-qr" || item.snapshot.QRVersion != version {
		t.Fatalf("transient QR read failure cleared the last valid QR: %+v", item.snapshot)
	}
	if retainedExpiry.IsZero() || !retainedExpiry.Equal(expires) {
		t.Fatalf("QR deadline changed after a transient read failure: %v != %v", retainedExpiry, expires)
	}

	s.recordQRCode(item, nil, now.Add(transientQRCodeGrace+time.Second))
	if len(item.qr) != 0 || item.snapshot.QRVersion != "" {
		t.Fatal("stale QR was retained after the transient failure grace period")
	}
}

func TestPostLoginSettleSharesQRCodeDeadline(t *testing.T) {
	identity := domain.Identity{UID: "u1", DouyinID: "account1", Nickname: "name"}
	browser := &fakeBrowser{observations: []domain.Observation{
		{Status: domain.WaitingQR, QR: []byte("qr")},
		{Status: domain.Identifying, Identity: identity, ChatReady: true},
		{Status: domain.Identifying, Identity: identity, ChatReady: true},
		{Status: domain.Identifying, Identity: identity, ChatReady: true},
	},
	}
	repository := &fakeRepository{}
	s := New(func(LoginRuntime) Browser { return browser }, &fakeRuntimePool{}, repository, Config{
		LoginTimeout: 40 * time.Millisecond, PollInterval: 5 * time.Millisecond,
		PostLoginStableFor: time.Second,
	})
	defer s.Close()
	session, err := s.Start("owner")
	if err != nil {
		t.Fatal(err)
	}
	result := awaitTerminal(t, s, session.ID)
	if result.Status != domain.Expired {
		t.Fatalf("post-login settling escaped the total login deadline: %+v", result)
	}
	if repository.saved.Load() != 0 {
		t.Fatal("credentials were saved after the total login deadline")
	}
}
