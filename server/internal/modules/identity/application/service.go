package application

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sparkpilot/server/internal/modules/identity/domain"
	"sync"
	"time"
)

var (
	ErrAdminRequired       = errors.New("administrator role required")
	ErrUserNotFound        = errors.New("platform user not found")
	ErrAdminStatusChange   = errors.New("administrator accounts cannot be disabled")
	ErrInvalidAccountState = errors.New("invalid platform user status")
	ErrRegistrationInvalid = errors.New("verified registration is invalid")
	ErrAccountExists       = errors.New("platform account already exists")
	ErrRecoveryUnavailable = errors.New("administrator recovery is unavailable")
	ErrRecoveryInvalid     = errors.New("administrator recovery token is invalid or expired")
	ErrAccountDisabled     = errors.New("platform account is disabled")
	ErrAdminCancellation   = errors.New("administrator must transfer the administrator role before cancelling the account")
	ErrIdentityMismatch    = errors.New("verified external identity does not belong to this platform account")
	ErrAccountCancelled    = errors.New("platform account is already cancelled")
	ErrLocalTestLogin      = errors.New("local test login is unavailable")
)

const SessionIdleTimeout = 72 * time.Hour

type Repository interface {
	Load() ([]domain.Credential, error)
}

type LocalTestAccount struct {
	Account string `json:"account"`
	Role    string `json:"role"`
}
type SessionRepository interface {
	SaveSession(token string, user domain.User, expires time.Time) error
	LoadSession(token string) (domain.User, time.Time, error)
	DeleteSession(token string) error
	DeleteExpiredSessions(now time.Time) error
}
type AdminRepository interface {
	ListUsers(adminID string, filter domain.UserFilter) (domain.UserPage, error)
	SetUserStatus(adminID, account, status, reason string, now time.Time) error
}
type VerifiedRegistrationRepository interface {
	RegisterVerified(input domain.VerifiedRegistration, userID string, now time.Time) (domain.User, bool, error)
}
type AccountLifecycleRepository interface {
	CancelVerified(userID, provider, subject string, now time.Time) error
}
type AdminRecoveryRepository interface {
	CreateAdminRecoveryToken(token string, now, expires time.Time) (domain.User, error)
	ConsumeAdminRecoveryToken(recoveryToken, sessionToken string, now, sessionExpires time.Time) (domain.User, error)
	TransferAdministrator(account string, now time.Time) error
}
type session struct {
	user    domain.User
	expires time.Time
}
type Service struct {
	mu                sync.Mutex
	users             []domain.Credential
	sessions          map[string]session
	sessionRepository SessionRepository
	adminRepository   AdminRepository
	registrationRepo  VerifiedRegistrationRepository
	recoveryRepo      AdminRecoveryRepository
	lifecycleRepo     AccountLifecycleRepository
}

func New(repo Repository) (*Service, error) {
	users, err := repo.Load()
	if err != nil {
		return nil, err
	}
	for index := range users {
		if users[index].User.Status == "" {
			users[index].User.Status = "active"
		}
		if users[index].User.LifecycleNo == 0 {
			users[index].User.LifecycleNo = 1
		}
	}
	sessions := SessionRepository(nil)
	if repository, ok := repo.(SessionRepository); ok {
		sessions = repository
		_ = sessions.DeleteExpiredSessions(time.Now())
	}
	admins := AdminRepository(nil)
	if repository, ok := repo.(AdminRepository); ok {
		admins = repository
	}
	registrations, _ := repo.(VerifiedRegistrationRepository)
	recovery, _ := repo.(AdminRecoveryRepository)
	lifecycle, _ := repo.(AccountLifecycleRepository)
	return &Service{users: users, sessions: make(map[string]session), sessionRepository: sessions, adminRepository: admins,
		registrationRepo: registrations, recoveryRepo: recovery, lifecycleRepo: lifecycle}, nil
}

func (s *Service) createSession(user domain.User) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	now := time.Now()
	expires := now.Add(SessionIdleTimeout)
	s.mu.Lock()
	for key, item := range s.sessions {
		if now.After(item.expires) {
			delete(s.sessions, key)
		}
	}
	s.sessions[token] = session{user, expires}
	s.mu.Unlock()
	if s.sessionRepository != nil {
		if err := s.sessionRepository.SaveSession(token, user, expires); err != nil {
			s.mu.Lock()
			delete(s.sessions, token)
			s.mu.Unlock()
			return "", err
		}
	}
	return token, nil
}

func (s *Service) Current(token string) (domain.User, bool) { return s.Authenticate(token) }

// RefreshSession records meaningful browser activity and moves the idle
// deadline forward. Automatic business work and polling do not call this
// method, so they cannot keep an unattended browser signed in indefinitely.
func (s *Service) RefreshSession(token string) (domain.User, time.Time, bool) {
	now := time.Now()
	if s.sessionRepository != nil {
		if token == "" {
			return domain.User{}, time.Time{}, false
		}
		user, currentExpiry, err := s.sessionRepository.LoadSession(token)
		if err != nil || !now.Before(currentExpiry) {
			if err == nil {
				_ = s.sessionRepository.DeleteSession(token)
			}
			return domain.User{}, time.Time{}, false
		}
		expires := now.Add(SessionIdleTimeout)
		if err = s.sessionRepository.SaveSession(token, user, expires); err != nil {
			// A failed renewal must not turn a still-valid session into a logout.
			return user, currentExpiry, true
		}
		return user, expires, true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.sessions[token]
	if !ok || !now.Before(item.expires) {
		if ok {
			delete(s.sessions, token)
		}
		return domain.User{}, time.Time{}, false
	}
	item.expires = now.Add(SessionIdleTimeout)
	s.sessions[token] = item
	return item.user, item.expires, true
}

func (s *Service) LocalTestAccounts(allowed map[string]bool) []LocalTestAccount {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]LocalTestAccount, 0, len(allowed))
	for _, item := range s.users {
		if allowed[item.User.Account] && item.User.Status == "active" {
			result = append(result, LocalTestAccount{Account: item.User.Account, Role: item.User.Role})
		}
	}
	return result
}

func (s *Service) LoginLocalTest(account string, allowed map[string]bool) (string, domain.User, error) {
	if !allowed[account] {
		return "", domain.User{}, ErrLocalTestLogin
	}
	s.mu.Lock()
	var user domain.User
	for _, item := range s.users {
		if item.User.Account == account && item.User.Status == "active" {
			user = item.User
			break
		}
	}
	s.mu.Unlock()
	if user.ID == "" {
		return "", domain.User{}, ErrLocalTestLogin
	}
	token, err := s.createSession(user)
	return token, user, err
}

func (s *Service) ListUsers(adminID string, filter domain.UserFilter) (domain.UserPage, error) {
	if s.adminRepository == nil {
		return domain.UserPage{}, errors.New("administrator repository unavailable")
	}
	return s.adminRepository.ListUsers(adminID, filter)
}

func (s *Service) SetUserStatus(adminID, account, status, reason string) error {
	if s.adminRepository == nil {
		return errors.New("administrator repository unavailable")
	}
	if err := s.adminRepository.SetUserStatus(adminID, account, status, reason, time.Now()); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var targetID string
	for index := range s.users {
		if s.users[index].User.Account == account {
			s.users[index].User.Status = status
			targetID = s.users[index].User.ID
		}
	}
	if status == "disabled" {
		for key, item := range s.sessions {
			if item.user.ID == targetID {
				delete(s.sessions, key)
			}
		}
	}
	return nil
}
func (s *Service) Authenticate(token string) (domain.User, bool) {
	// Persistent sessions are reloaded on every request so role transfers and
	// server-side revocation take effect without restarting the HTTP process.
	if s.sessionRepository != nil {
		if token == "" {
			return domain.User{}, false
		}
		user, expires, err := s.sessionRepository.LoadSession(token)
		if err != nil || time.Now().After(expires) {
			if err == nil {
				_ = s.sessionRepository.DeleteSession(token)
			}
			return domain.User{}, false
		}
		return user, true
	}
	s.mu.Lock()
	item, ok := s.sessions[token]
	if ok && time.Now().After(item.expires) {
		delete(s.sessions, token)
		s.mu.Unlock()
		if s.sessionRepository != nil {
			_ = s.sessionRepository.DeleteSession(token)
		}
		return domain.User{}, false
	}
	if ok {
		s.mu.Unlock()
		return item.user, true
	}
	s.mu.Unlock()
	return domain.User{}, false
}
func (s *Service) Logout(token string) {
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
	if s.sessionRepository != nil {
		_ = s.sessionRepository.DeleteSession(token)
	}
}
