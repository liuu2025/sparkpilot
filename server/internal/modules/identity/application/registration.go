package application

import (
	"crypto/rand"
	"encoding/hex"
	"sparkpilot/server/internal/modules/identity/domain"
	"strings"
	"time"
)

// RegisterVerified creates an account only after an identity adapter has
// verified the external subject. The first verified registration in a fresh
// production database becomes the sole administrator atomically.
func (s *Service) RegisterVerified(input domain.VerifiedRegistration) (domain.User, bool, error) {
	input.Provider = strings.TrimSpace(input.Provider)
	input.Subject = strings.TrimSpace(input.Subject)
	input.Account = strings.TrimSpace(input.Account)
	if s.registrationRepo == nil || input.Provider == "" || len(input.Provider) > 50 ||
		input.Subject == "" || len(input.Subject) > 255 || len(input.Account) > 64 {
		return domain.User{}, false, ErrRegistrationInvalid
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return domain.User{}, false, err
	}
	return s.registrationRepo.RegisterVerified(input, hex.EncodeToString(id), time.Now())
}

// LoginVerified completes a verified external login. Unknown subjects are
// registered, while a previously cancelled subject starts a new lifecycle on
// the same platform account number.
func (s *Service) LoginVerified(provider, subject string) (string, domain.User, bool, error) {
	user, registered, err := s.RegisterVerified(domain.VerifiedRegistration{Provider: provider, Subject: subject})
	if err != nil {
		return "", domain.User{}, false, err
	}
	if user.Status == "disabled" {
		return "", domain.User{}, false, ErrAccountDisabled
	}
	token, err := s.createSession(user)
	return token, user, registered, err
}

func (s *Service) CancelVerified(userID, provider, subject string) error {
	if s.lifecycleRepo == nil || strings.TrimSpace(userID) == "" || strings.TrimSpace(subject) == "" {
		return ErrIdentityMismatch
	}
	if err := s.lifecycleRepo.CancelVerified(userID, strings.TrimSpace(provider), strings.TrimSpace(subject), time.Now()); err != nil {
		return err
	}
	s.mu.Lock()
	for key, item := range s.sessions {
		if item.user.ID == userID {
			delete(s.sessions, key)
		}
	}
	s.mu.Unlock()
	return nil
}
