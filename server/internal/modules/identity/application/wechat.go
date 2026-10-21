package application

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sparkpilot/server/internal/modules/identity/domain"
	"strings"
	"sync"
	"time"
)

var (
	ErrVerificationUnavailable = errors.New("wechat verification is unavailable")
	ErrAttemptNotFound         = errors.New("verification attempt not found")
	ErrAttemptOwnerMismatch    = errors.New("verification attempt does not belong to this session")
	ErrAttemptBrowserMismatch  = errors.New("verification attempt does not belong to this browser")
	ErrAttemptIntegrity        = errors.New("verification attempt integrity check failed")
	ErrUniversalCodeFormat     = errors.New("universal verification code must contain six digits")
	ErrUniversalCodeInvalid    = errors.New("universal verification code is invalid or expired")
)

type VerificationHub interface {
	Create(expireSeconds int, sessionTag string) (domain.HubCode, error)
	Check(pollToken string) (domain.HubCheck, error)
	VerifyUniversal(code string) (domain.HubCheck, error)
}

type pendingAttempt struct {
	public       domain.VerificationAttempt
	pollToken    string
	ownerUserID  string
	browserToken string
	sessionToken string
	completedAt  *time.Time
}

type WechatService struct {
	mu       sync.Mutex
	hub      VerificationHub
	identity *Service
	attempts map[string]*pendingAttempt
	now      func() time.Time
}

func NewWechatService(hub VerificationHub, identity *Service) *WechatService {
	return &WechatService{hub: hub, identity: identity, attempts: map[string]*pendingAttempt{}, now: time.Now}
}

// LoginWithUniversalCode consumes the one-time code obtained by the user from
// the WeChat official account. The hub is the only component that sees the
// code-to-openid mapping; Sparkpilot reuses the same verified identity flow as
// the polling login method.
func (s *WechatService) LoginWithUniversalCode(code string, browsers ...string) (string, domain.User, bool, error) {
	if s == nil || s.hub == nil || s.identity == nil {
		return "", domain.User{}, false, ErrVerificationUnavailable
	}
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return "", domain.User{}, false, ErrUniversalCodeFormat
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return "", domain.User{}, false, ErrUniversalCodeFormat
		}
	}
	checked, err := s.hub.VerifyUniversal(code)
	if err != nil {
		return "", domain.User{}, false, fmt.Errorf("verify universal code: %w", err)
	}
	if !checked.Verified || strings.TrimSpace(checked.Subject) == "" {
		return "", domain.User{}, false, ErrUniversalCodeInvalid
	}
	token, user, registered, err := s.identity.LoginVerified("wechat_mp", checked.Subject)
	if err != nil {
		return "", domain.User{}, false, fmt.Errorf("complete verified login: %w", err)
	}
	return token, user, registered, nil
}

func randomHex(bytes int) (string, error) {
	value := make([]byte, bytes)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func (s *WechatService) Start(purpose domain.VerificationPurpose, ownerUserID, browserToken string) (domain.VerificationAttempt, error) {
	if s == nil || s.hub == nil || s.identity == nil {
		return domain.VerificationAttempt{}, ErrVerificationUnavailable
	}
	if purpose != domain.PurposeLogin && purpose != domain.PurposeCancelAccount {
		return domain.VerificationAttempt{}, ErrRegistrationInvalid
	}
	if purpose == domain.PurposeCancelAccount && ownerUserID == "" {
		return domain.VerificationAttempt{}, ErrAttemptOwnerMismatch
	}
	if strings.TrimSpace(browserToken) == "" {
		return domain.VerificationAttempt{}, ErrAttemptBrowserMismatch
	}
	now := s.now().UTC()
	s.mu.Lock()
	s.cleanupLocked(now)
	if current, ok := s.pendingForBrowserLocked(purpose, ownerUserID, browserToken, now); ok {
		s.mu.Unlock()
		return current, nil
	}
	s.mu.Unlock()
	id, err := randomHex(32)
	if err != nil {
		return domain.VerificationAttempt{}, err
	}
	sessionTag, err := randomHex(32)
	if err != nil {
		return domain.VerificationAttempt{}, err
	}
	created, err := s.hub.Create(180, sessionTag)
	if err != nil {
		return domain.VerificationAttempt{}, err
	}
	if len(created.Code) != 6 || strings.TrimSpace(created.PollToken) == "" || created.ExpireSeconds < 1 {
		return domain.VerificationAttempt{}, ErrVerificationUnavailable
	}
	item := &pendingAttempt{public: domain.VerificationAttempt{ID: id, Purpose: purpose, Code: created.Code,
		Status: "pending", ExpiresAt: now.Add(time.Duration(created.ExpireSeconds) * time.Second), PollAfterMS: 1500},
		pollToken: created.PollToken, ownerUserID: ownerUserID, browserToken: browserToken}
	s.mu.Lock()
	s.cleanupLocked(now)
	if current, ok := s.pendingForBrowserLocked(purpose, ownerUserID, browserToken, now); ok {
		s.mu.Unlock()
		return current, nil
	}
	s.attempts[id] = item
	s.mu.Unlock()
	return item.public, nil
}

func (s *WechatService) pendingForBrowserLocked(purpose domain.VerificationPurpose, ownerUserID, browserToken string, now time.Time) (domain.VerificationAttempt, bool) {
	for _, item := range s.attempts {
		if item.public.Purpose == purpose && item.ownerUserID == ownerUserID && item.browserToken == browserToken &&
			item.public.Status == "pending" && now.Before(item.public.ExpiresAt) {
			return item.public, true
		}
	}
	return domain.VerificationAttempt{}, false
}

// Check polls the hub and performs the terminal action exactly once. A
// temporary hub error is returned without changing the pending attempt.
func (s *WechatService) Check(id, requesterUserID, browserToken string) (domain.VerificationAttempt, string, error) {
	s.mu.Lock()
	item, ok := s.attempts[id]
	if !ok {
		s.mu.Unlock()
		return domain.VerificationAttempt{}, "", ErrAttemptNotFound
	}
	if strings.TrimSpace(browserToken) == "" || item.browserToken != browserToken {
		s.mu.Unlock()
		return domain.VerificationAttempt{}, "", ErrAttemptBrowserMismatch
	}
	if item.public.Status != "pending" {
		result, token := item.public, item.sessionToken
		s.mu.Unlock()
		return result, token, nil
	}
	if item.public.Purpose == domain.PurposeCancelAccount && item.ownerUserID != requesterUserID {
		s.mu.Unlock()
		return domain.VerificationAttempt{}, "", ErrAttemptOwnerMismatch
	}
	if !s.now().UTC().Before(item.public.ExpiresAt) {
		item.public.Status = "expired"
		result := item.public
		s.mu.Unlock()
		return result, "", nil
	}
	pollToken := item.pollToken
	s.mu.Unlock()

	checked, err := s.hub.Check(pollToken)
	if err != nil {
		return domain.VerificationAttempt{}, "", err
	}
	if checked.Status == "expired" {
		s.mu.Lock()
		defer s.mu.Unlock()
		if item.public.Status == "pending" {
			now := s.now().UTC()
			item.public.Status = "expired"
			item.public.Code = ""
			item.pollToken = ""
			item.completedAt = &now
		}
		return item.public, item.sessionToken, nil
	}
	if !checked.Verified {
		s.mu.Lock()
		result := item.public
		s.mu.Unlock()
		return result, "", nil
	}
	if strings.TrimSpace(checked.Subject) == "" {
		return domain.VerificationAttempt{}, "", ErrAttemptIntegrity
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if item.public.Status != "pending" {
		return item.public, item.sessionToken, nil
	}
	now := s.now().UTC()
	if item.public.Purpose == domain.PurposeLogin {
		token, user, registered, actionErr := s.identity.LoginVerified("wechat_mp", checked.Subject)
		if actionErr != nil {
			return domain.VerificationAttempt{}, "", actionErr
		}
		item.public.Status, item.public.User, item.public.Registered = "verified", &user, registered
		item.sessionToken = token
	} else {
		if actionErr := s.identity.CancelVerified(item.ownerUserID, "wechat_mp", checked.Subject); actionErr != nil {
			return domain.VerificationAttempt{}, "", actionErr
		}
		item.public.Status = "cancelled"
	}
	item.public.Code = ""
	item.pollToken = ""
	item.completedAt = &now
	return item.public, item.sessionToken, nil
}

func (s *WechatService) cleanupLocked(now time.Time) {
	for id, item := range s.attempts {
		if item.completedAt != nil && now.Sub(*item.completedAt) > 10*time.Minute {
			delete(s.attempts, id)
		} else if now.Sub(item.public.ExpiresAt) > 10*time.Minute {
			delete(s.attempts, id)
		}
	}
}
