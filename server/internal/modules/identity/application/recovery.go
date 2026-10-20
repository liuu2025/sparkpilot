package application

import (
	"crypto/rand"
	"encoding/hex"
	"sparkpilot/server/internal/modules/identity/domain"
	"strings"
	"time"
)

const (
	DefaultRecoveryTTL = 10 * time.Minute
	MaximumRecoveryTTL = 30 * time.Minute
)

func randomToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func (s *Service) CreateAdminRecoveryToken(ttl time.Duration) (string, domain.User, time.Time, error) {
	if s.recoveryRepo == nil || ttl < time.Minute || ttl > MaximumRecoveryTTL {
		return "", domain.User{}, time.Time{}, ErrRecoveryUnavailable
	}
	token, err := randomToken()
	if err != nil {
		return "", domain.User{}, time.Time{}, err
	}
	now := time.Now()
	expires := now.Add(ttl)
	user, err := s.recoveryRepo.CreateAdminRecoveryToken(token, now, expires)
	return token, user, expires, err
}

func (s *Service) ConsumeAdminRecoveryToken(token string) (string, domain.User, error) {
	if s.recoveryRepo == nil || strings.TrimSpace(token) == "" {
		return "", domain.User{}, ErrRecoveryInvalid
	}
	sessionToken, err := randomToken()
	if err != nil {
		return "", domain.User{}, err
	}
	now := time.Now()
	user, err := s.recoveryRepo.ConsumeAdminRecoveryToken(strings.TrimSpace(token), sessionToken, now, now.Add(SessionIdleTimeout))
	if err != nil {
		return "", domain.User{}, err
	}
	return sessionToken, user, nil
}

func (s *Service) TransferAdministrator(account string) error {
	if s.recoveryRepo == nil || strings.TrimSpace(account) == "" {
		return ErrUserNotFound
	}
	return s.recoveryRepo.TransferAdministrator(strings.TrimSpace(account), time.Now())
}
