package application

import (
	"sparkpilot/server/internal/modules/identity/domain"
	"testing"
	"time"
)

type fakeHub struct {
	pollToken   string
	createCount int
	expired     bool
}

func (f *fakeHub) Create(expireSeconds int, sessionTag string) (domain.HubCode, error) {
	if expireSeconds != 180 || sessionTag == "" {
		return domain.HubCode{}, ErrVerificationUnavailable
	}
	f.pollToken = "poll-token"
	f.createCount++
	return domain.HubCode{Code: "123456", PollToken: f.pollToken, Project: "sparkpilot", ExpireSeconds: 180}, nil
}

func (f *fakeHub) Check(pollToken string) (domain.HubCheck, error) {
	if pollToken != f.pollToken {
		return domain.HubCheck{}, ErrAttemptIntegrity
	}
	if f.expired {
		return domain.HubCheck{Status: "expired", ErrorType: "code_not_found"}, nil
	}
	return domain.HubCheck{Verified: true, Subject: "openid", Project: "sparkpilot"}, nil
}

func (f *fakeHub) VerifyUniversal(string) (domain.HubCheck, error) {
	return domain.HubCheck{Verified: true, Subject: "openid", Project: "sparkpilot"}, nil
}

type memoryRegistration struct{ user domain.User }

func (m *memoryRegistration) Load() ([]domain.Credential, error) { return nil, nil }
func (m *memoryRegistration) Save([]domain.Credential) error     { return nil }
func (m *memoryRegistration) RegisterVerified(_ domain.VerifiedRegistration, id string, _ time.Time) (domain.User, bool, error) {
	if m.user.ID == "" {
		m.user = domain.User{ID: id, Account: "100000", Role: "admin", Status: "active", LifecycleNo: 1}
		return m.user, true, nil
	}
	return m.user, false, nil
}

func TestWechatAttemptDoesNotExposeSubjectAndCreatesSession(t *testing.T) {
	repository := &memoryRegistration{}
	identity, err := New(repository)
	if err != nil {
		t.Fatal(err)
	}
	service := NewWechatService(&fakeHub{}, identity)
	attempt, err := service.Start(domain.PurposeLogin, "", "browser-a")
	if err != nil || attempt.Code != "123456" || attempt.Status != "pending" {
		t.Fatalf("start=%+v err=%v", attempt, err)
	}
	result, token, err := service.Check(attempt.ID, "", "browser-a")
	if err != nil || result.Status != "verified" || token == "" || result.Code != "" || result.User == nil {
		t.Fatalf("check=%+v token=%t err=%v", result, token != "", err)
	}
	if current, ok := identity.Authenticate(token); !ok || current.ID != result.User.ID {
		t.Fatal("verified session was not created")
	}
}

func TestWechatAttemptReusesActiveBrowserFlowAndRejectsAnotherBrowser(t *testing.T) {
	repository := &memoryRegistration{}
	identity, err := New(repository)
	if err != nil {
		t.Fatal(err)
	}
	hub := &fakeHub{}
	service := NewWechatService(hub, identity)
	first, err := service.Start(domain.PurposeLogin, "", "browser-a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Start(domain.PurposeLogin, "", "browser-a")
	if err != nil || second.ID != first.ID || second.Code != first.Code || hub.createCount != 1 {
		t.Fatalf("active attempt was not reused: first=%+v second=%+v creates=%d err=%v", first, second, hub.createCount, err)
	}
	if _, _, err = service.Check(first.ID, "", "browser-b"); err != ErrAttemptBrowserMismatch {
		t.Fatalf("other browser check error=%v", err)
	}
	third, err := service.Start(domain.PurposeLogin, "", "browser-b")
	if err != nil || third.ID == first.ID || hub.createCount != 2 {
		t.Fatalf("other browser did not receive a distinct attempt: third=%+v creates=%d err=%v", third, hub.createCount, err)
	}
}

func TestUniversalCodeUsesSameVerifiedIdentityFlow(t *testing.T) {
	repository := &memoryRegistration{}
	identity, err := New(repository)
	if err != nil {
		t.Fatal(err)
	}
	service := NewWechatService(&fakeHub{}, identity)
	token, user, registered, err := service.LoginWithUniversalCode("123456")
	if err != nil || token == "" || !registered || user.ID == "" {
		t.Fatalf("token=%t user=%+v registered=%v err=%v", token != "", user, registered, err)
	}
	if _, _, _, err = service.LoginWithUniversalCode("12a456"); err != ErrUniversalCodeFormat {
		t.Fatalf("invalid format error=%v", err)
	}
}

func TestWechatAttemptUsesHubExpiryImmediately(t *testing.T) {
	repository := &memoryRegistration{}
	identity, err := New(repository)
	if err != nil {
		t.Fatal(err)
	}
	hub := &fakeHub{expired: true}
	service := NewWechatService(hub, identity)
	attempt, err := service.Start(domain.PurposeLogin, "", "browser-a")
	if err != nil {
		t.Fatal(err)
	}
	result, token, err := service.Check(attempt.ID, "", "browser-a")
	if err != nil || result.Status != "expired" || result.Code != "" || token != "" {
		t.Fatalf("result=%+v token=%q err=%v", result, token, err)
	}
}
