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
	observation    domain.Observation
	observations   []domain.Observation
	observed       atomic.Int32
	verifyErr      error
	verified       atomic.Bool
	identityOpened atomic.Bool
}

func (f *fakeBrowser) Open(context.Context) error { return nil }
func (f *fakeBrowser) OpenIdentity(context.Context) error {
	f.identityOpened.Store(true)
	return nil
}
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
func (f *fakeBrowser) Verify(context.Context, []byte, domain.Identity) error {
	f.verified.Store(true)
	return f.verifyErr
}
func (f *fakeBrowser) Close() {}

type fakeRepository struct{ saved atomic.Int32 }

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

func TestCredentialsRequireSuccessfulRestore(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "restored", true: "mismatch"}[fail], func(t *testing.T) {
			t.Parallel()
			b := &fakeBrowser{observation: domain.Observation{Status: domain.Identifying, Identity: domain.Identity{UID: "u1", DouyinID: "account1", Nickname: "name"}}}
			if fail {
				b.verifyErr = errors.New("identity mismatch")
			}
			repo := &fakeRepository{}
			pool := &fakeRuntimePool{}
			s := New(func(LoginRuntime) Browser { return b }, pool, repo, Config{PollInterval: 10 * time.Millisecond})
			defer s.Close()
			session, err := s.Start()
			if err != nil {
				t.Fatal(err)
			}
			result := awaitTerminal(t, s, session.ID)
			if !b.verified.Load() {
				t.Fatal("restore verification skipped")
			}
			if fail {
				if result.Status != domain.Failed || repo.saved.Load() != 0 {
					t.Fatal("unverified credentials were accepted")
				}
			} else if result.Status != domain.LoggedIn || repo.saved.Load() != 1 {
				t.Fatal("verified credentials not saved")
			}
		})
	}
}

func TestMissingIdentityWaitsAndCanBeCancelled(t *testing.T) {
	b := &fakeBrowser{observation: domain.Observation{Status: domain.Identifying}}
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

func TestLoginCapacityAndOwnerResume(t *testing.T) {
	browsers := make(chan *fakeBrowser, 2)
	for i := 0; i < 2; i++ {
		browsers <- &fakeBrowser{observation: domain.Observation{Status: domain.WaitingQR}}
	}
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
	second, err := s.Start("owner-b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Start("owner-c"); !errors.Is(err, ErrCapacity) {
		t.Fatal("third owner exceeded login capacity")
	}
	_ = s.Submit(first.ID, domain.Action{Kind: "cancel"})
	_ = s.Submit(second.ID, domain.Action{Kind: "cancel"})
	_ = awaitTerminal(t, s, first.ID)
	_ = awaitTerminal(t, s, second.ID)
}

func TestLoginWindowExpiresAfterPageBecomesActionable(t *testing.T) {
	browser := &fakeBrowser{observation: domain.Observation{Status: domain.WaitingQR}}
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

func TestLoginMovesFromJingxuanToChatBeforeIdentity(t *testing.T) {
	identity := domain.Identity{UID: "u1", DouyinID: "account1", Nickname: "name"}
	browser := &fakeBrowser{observations: []domain.Observation{
		{Status: domain.WaitingQR},
		{Status: domain.Identifying},
		{Status: domain.Identifying, Identity: identity},
		{Status: domain.Identifying, Identity: identity},
		{Status: domain.Identifying, Identity: identity},
	}}
	s := New(func(LoginRuntime) Browser { return browser }, &fakeRuntimePool{}, &fakeRepository{}, Config{PollInterval: 5 * time.Millisecond})
	defer s.Close()
	session, err := s.Start("owner")
	if err != nil {
		t.Fatal(err)
	}
	result := awaitTerminal(t, s, session.ID)
	if result.Status != domain.LoggedIn || !browser.identityOpened.Load() {
		t.Fatal("chat identity page was not opened after login")
	}
}
