package application

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sparkpilot/server/internal/modules/identity/domain"
	"strings"
	"time"
)

type LoginAttempt struct {
	ExpireSeconds                                                                                                 int
	ID, Project, BrowserHash, OwnerID, Flow, RequestID, SessionTag, Code, PollToken, Subject, SessionToken, State string
	Purpose                                                                                                       domain.VerificationPurpose
	ExpiresAt, RecoveryUntil, ResultUntil, CreatedAt                                                              int64
	NextRetryAt                                                                                                   int64
	User                                                                                                          *domain.User
	Registered                                                                                                    bool
}
type LoginAttemptStore interface {
	FindLogin(project, browser, flow string, now time.Time) (LoginAttempt, error)
	PrepareLogin(project, browser, owner, flow, code string, purpose domain.VerificationPurpose, now time.Time) (LoginAttempt, error)
	LoadLogin(id string) (LoginAttempt, error)
	ClaimLogin(id, lease string, now time.Time) (bool, error)
	SaveLogin(LoginAttempt, string) error
	CompleteLogin(LoginAttempt, string, time.Time) (LoginAttempt, error)
}
type V2VerificationHub interface {
	CreateV2(int, string, string) (domain.HubCode, error)
	CheckV2(string, string) (domain.HubCheck, error)
	VerifyUniversalV2(string, string, string) (domain.HubCheck, error)
}
type DurableWechatService struct {
	Hub      V2VerificationHub
	Store    LoginAttemptStore
	Identity *Service
	Project  string
}

func LoginBrowserHash(browser string) string {
	sum := sha256.Sum256([]byte(browser))
	return hex.EncodeToString(sum[:])
}
func (s *DurableWechatService) CurrentUniversal(browser string) (domain.VerificationAttempt, string, error) {
	if browser == "" {
		return domain.VerificationAttempt{}, "", ErrAttemptNotFound
	}
	a, err := s.Store.FindLogin(s.Project, browser, "universal", time.Now())
	if err != nil {
		return domain.VerificationAttempt{}, "", err
	}
	a, token, err := s.advance(a, browser, "")
	return s.public(a, ""), token, err
}

func (s *DurableWechatService) Start(purpose domain.VerificationPurpose, owner, browser string) (domain.VerificationAttempt, error) {
	if purpose != domain.PurposeLogin && purpose != domain.PurposeCancelAccount {
		return domain.VerificationAttempt{}, ErrRegistrationInvalid
	}
	if browser == "" {
		return domain.VerificationAttempt{}, ErrAttemptBrowserMismatch
	}
	if purpose == domain.PurposeCancelAccount && owner == "" {
		return domain.VerificationAttempt{}, ErrAttemptOwnerMismatch
	}
	a, err := s.Store.PrepareLogin(s.Project, browser, owner, "page", "", purpose, time.Now())
	if err != nil {
		return domain.VerificationAttempt{}, err
	}
	a, _, err = s.advance(a, browser, owner)
	if err != nil {
		return s.public(a, "状态暂时无法确认，正在恢复"), nil
	}
	return s.public(a, ""), nil
}
func (s *DurableWechatService) Check(id, owner, browser string) (domain.VerificationAttempt, string, error) {
	a, err := s.Store.LoadLogin(id)
	if err != nil {
		return domain.VerificationAttempt{}, "", err
	}
	if a.Project != s.Project {
		return domain.VerificationAttempt{}, "", ErrAttemptNotFound
	}
	a, token, err := s.advance(a, browser, owner)
	return s.public(a, ""), token, err
}
func (s *DurableWechatService) LoginWithUniversalCode(code string, browsers ...string) (string, domain.User, bool, error) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return "", domain.User{}, false, ErrUniversalCodeFormat
	}
	for _, ch := range code {
		if ch < '0' || ch > '9' {
			return "", domain.User{}, false, ErrUniversalCodeFormat
		}
	}
	if len(browsers) == 0 || browsers[0] == "" {
		return "", domain.User{}, false, ErrAttemptBrowserMismatch
	}
	a, err := s.Store.PrepareLogin(s.Project, browsers[0], "", "universal", code, domain.PurposeLogin, time.Now())
	if err != nil {
		return "", domain.User{}, false, err
	}
	a, token, err := s.advance(a, browsers[0], "")
	if err != nil {
		return "", domain.User{}, false, err
	}
	if a.State == "expired" {
		return "", domain.User{}, false, ErrUniversalCodeInvalid
	}
	if token == "" || a.User == nil {
		return "", domain.User{}, false, ErrVerificationUnavailable
	}
	return token, *a.User, a.Registered, nil
}
func (s *DurableWechatService) public(a LoginAttempt, message string) domain.VerificationAttempt {
	status := "pending"
	if a.State == "completed" {
		status = "verified"
		if a.Purpose == domain.PurposeCancelAccount {
			status = "cancelled"
		}
	} else if a.State == "expired" {
		status = "expired"
	}
	code := a.Code
	if a.Flow != "page" || status != "pending" || time.Now().Unix() >= a.ExpiresAt {
		code = ""
	}
	pollAfter := int(a.NextRetryAt - time.Now().UnixMilli())
	if pollAfter < 1500 {
		pollAfter = 1500
	}
	return domain.VerificationAttempt{ID: a.ID, Purpose: a.Purpose, Code: code, Status: status, ExpiresAt: time.Unix(a.ExpiresAt, 0).UTC(), PollAfterMS: pollAfter, User: a.User, Registered: a.Registered, Message: message}
}
func (s *DurableWechatService) advance(a LoginAttempt, browser, owner string) (LoginAttempt, string, error) {
	if browser == "" || a.BrowserHash != LoginBrowserHash(browser) {
		return a, "", ErrAttemptBrowserMismatch
	}
	if a.State != "completed" && a.Purpose == domain.PurposeCancelAccount && a.OwnerID != owner {
		return a, "", ErrAttemptOwnerMismatch
	}
	if a.State == "completed" {
		if time.Now().Unix() >= a.RecoveryUntil {
			return a, "", ErrAttemptNotFound
		}
		if a.SessionToken != "" {
			if _, ok := s.Identity.Authenticate(a.SessionToken); !ok {
				return a, "", ErrAttemptNotFound
			}
		}
		return a, a.SessionToken, nil
	}
	if a.State == "expired" {
		return a, "", nil
	}
	if time.Now().UnixMilli() < a.NextRetryAt {
		return a, "", ErrVerificationUnavailable
	}
	lease, err := randomHex(16)
	if err != nil {
		return a, "", err
	}
	ok, err := s.Store.ClaimLogin(a.ID, lease, time.Now())
	if err != nil {
		return a, "", err
	}
	if !ok {
		return a, "", ErrVerificationUnavailable
	}
	a, err = s.Store.LoadLogin(a.ID)
	if err != nil {
		return a, "", err
	}
	if time.Now().UnixMilli() < a.NextRetryAt {
		if err = s.Store.SaveLogin(a, lease); err != nil {
			return a, "", err
		}
		return a, "", ErrVerificationUnavailable
	}
	finish := func(e error) (LoginAttempt, string, error) {
		if e != nil {
			delay := 5 * time.Second
			var retry interface{ RetryDelay() time.Duration }
			if errors.As(e, &retry) && retry.RetryDelay() > delay {
				delay = retry.RetryDelay()
			}
			a.NextRetryAt = time.Now().Add(delay).UnixMilli()
		} else {
			a.NextRetryAt = time.Now().Add(1500 * time.Millisecond).UnixMilli()
		}
		if saveErr := s.Store.SaveLogin(a, lease); saveErr != nil {
			return a, "", saveErr
		}
		return a, "", e
	}
	if time.Now().Unix() >= a.RecoveryUntil {
		a.State = "expired"
		return finish(nil)
	}
	if a.Flow == "page" && a.State == "creating" {
		created, e := s.Hub.CreateV2(a.ExpireSeconds, a.RequestID, a.SessionTag)
		if e != nil {
			if terminalLoginError(e) {
				a.State = "expired"
			}
			return finish(e)
		}
		a.Code = created.Code
		a.PollToken = created.PollToken
		a.ExpiresAt = created.ExpiresAt
		a.RecoveryUntil = created.RecoveryExpiresAt
		a.State = "pending"
		if err = s.Store.SaveLogin(a, lease); err != nil {
			return a, "", err
		}
		return a, "", nil
	}
	var check domain.HubCheck
	if a.Subject == "" {
		if a.Flow == "page" {
			check, err = s.Hub.CheckV2(a.PollToken, a.SessionTag)
		} else {
			check, err = s.Hub.VerifyUniversalV2(a.Code, a.RequestID, a.SessionTag)
		}
		if err != nil {
			if terminalLoginError(err) {
				a.State = "expired"
			}
			return finish(err)
		}
		if !check.Verified {
			if time.Now().Unix() >= a.ExpiresAt {
				a.State = "expired"
			}
			return finish(nil)
		}
		if check.ResultExpiresAt <= time.Now().Unix() {
			a.State = "expired"
			return finish(nil)
		}
		a.Subject = check.Subject
		a.ResultUntil = check.ResultExpiresAt
		a.State = "confirming"
	}
	// Local completion and session creation commit together in the store.
	if time.Now().Unix() >= a.ResultUntil {
		a.State = "expired"
		return finish(nil)
	}
	completed, completeErr := s.Store.CompleteLogin(a, lease, time.Now())
	err = completeErr
	if err != nil {
		if errors.Is(err, ErrAccountDisabled) || errors.Is(err, ErrAdminCancellation) || errors.Is(err, ErrIdentityMismatch) || errors.Is(err, ErrAccountCancelled) {
			a.State = "expired"
		}
		return finish(err)
	}
	return completed, completed.SessionToken, nil
}
func terminalLoginError(err error) bool {
	var e interface{ MachineCode() string }
	if !errors.As(err, &e) {
		return false
	}
	switch e.MachineCode() {
	case "code_not_found", "request_expired", "code_already_used", "wrong_code_flow", "idempotency_conflict", "invalid_param":
		return true
	}
	return false
}
