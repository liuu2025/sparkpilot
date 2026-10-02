package application

import (
	"sparkpilot/server/internal/modules/subscription/domain"
	"strings"
	"time"
)

type Service struct{ repository Repository }

func New(repository Repository) *Service { return &Service{repository: repository} }

func (s *Service) Status(ownerID string) (domain.Status, error) {
	return s.repository.Status(ownerID, time.Now())
}

func (s *Service) ListOffers(ownerID string) ([]domain.Offer, error) {
	return s.repository.ListOffers(ownerID, time.Now())
}

func (s *Service) Claim(ownerID, offerID string) (domain.Entitlement, error) {
	if strings.TrimSpace(offerID) == "" {
		return domain.Entitlement{}, ErrOfferNotFound
	}
	return s.repository.Claim(ownerID, offerID, time.Now())
}

func (s *Service) CreateOffer(adminID string, input domain.CreateOffer) (domain.Offer, error) {
	if err := validate(input.ValidityType, input.DurationDays, input.FixedExpiresAt); err != nil ||
		strings.TrimSpace(input.Name) == "" || !input.ClaimEndAt.After(input.ClaimStartAt) ||
		(input.FixedExpiresAt != nil && !input.FixedExpiresAt.After(input.ClaimStartAt)) {
		return domain.Offer{}, ErrInvalidPackage
	}
	return s.repository.CreateOffer(adminID, input, time.Now())
}

func (s *Service) Grant(adminID string, input domain.DirectGrant) (domain.Entitlement, error) {
	if strings.TrimSpace(input.TargetAccount) == "" || validate(input.ValidityType, input.DurationDays, input.FixedExpiresAt) != nil {
		return domain.Entitlement{}, ErrInvalidPackage
	}
	return s.repository.Grant(adminID, input, time.Now())
}

func (s *Service) HasActive(ownerID string, at time.Time) (bool, error) {
	return s.repository.HasActive(ownerID, at)
}

func (s *Service) ReserveDailyTargets(ownerID, douyinUID string, requested int, at time.Time) (domain.Allowance, error) {
	return s.repository.ReserveDailyTargets(ownerID, douyinUID, requested, at)
}

func (s *Service) DailyTargetUsage(ownerID, douyinUID string, at time.Time) (used, limit int, unlimited bool, err error) {
	return s.repository.DailyTargetUsage(ownerID, douyinUID, at)
}

func validate(kind string, days *int, fixed *time.Time) error {
	switch kind {
	case "duration":
		if days == nil || (*days != 7 && *days != 30 && *days != 90) || fixed != nil {
			return ErrInvalidPackage
		}
	case "fixed_date":
		if days != nil || fixed == nil || !fixed.After(time.Now()) {
			return ErrInvalidPackage
		}
	default:
		return ErrInvalidPackage
	}
	return nil
}
