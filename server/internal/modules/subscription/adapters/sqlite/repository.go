package sqlite

import (
	"database/sql"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

type Repository struct {
	DB      *sql.DB
	CodeKey []byte
}

func (r Repository) Status(ownerID string, now time.Time) (domain.Status, error) {
	tier, unlimited, longTerm, err := resolveEffectiveTier(r.DB, ownerID, now)
	if err != nil {
		return domain.Status{}, err
	}
	quota, err := r.quotaStatusWithTier(ownerID, tier, now)
	if err != nil {
		return domain.Status{}, err
	}
	tiers, _ := listAllTierConfigs(r.DB, true, now)
	limit := quota.DailyLimit
	status := domain.Status{
		Unlimited:          unlimited,
		TierCode:           tier.TierCode,
		TierName:           tier.DisplayName,
		TierLimits:         tier,
		Tiers:              tiers,
		DailyTargetLimit:   &limit,
		Entitlements:       []domain.Entitlement{},
		LongTermAuthorized: longTerm,
		Quota:              quota,
	}
	if status.Unlimited {
		status.Active, status.DailyTargetLimit = true, nil
	} else if longTerm {
		status.Active = true
	}
	rows, err := r.DB.Query(`SELECT id,source,COALESCE(offer_id,''),validity_type,duration_days,starts_at,expires_at,tier_code
	  FROM package_entitlements WHERE owner_user_id=? AND expires_at>? AND terminated_at IS NULL ORDER BY starts_at,id`, ownerID, now.UTC().UnixMilli())
	if err != nil {
		return domain.Status{}, err
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := scanEntitlement(rows, now)
		if scanErr != nil {
			return domain.Status{}, scanErr
		}
		status.Entitlements = append(status.Entitlements, item)
		if item.CurrentlyActive {
			status.Active = true
		}
	}
	if err = rows.Err(); err != nil {
		return domain.Status{}, err
	}
	if !status.Unlimited && !longTerm && status.Active {
		coverageEnd := now.UTC()
		for _, item := range status.Entitlements {
			if !item.StartsAt.After(coverageEnd) && item.ExpiresAt.After(coverageEnd) && (status.TierCode == "" || item.TierCode == status.TierCode) {
				coverageEnd = item.ExpiresAt
			}
		}
		if coverageEnd.After(now.UTC()) {
			status.ActiveUntil = &coverageEnd
		}
	}
	return status, nil
}

func (r Repository) Summary(ownerID string, now time.Time) (domain.Summary, error) {
	status, err := r.Status(ownerID, now)
	if err != nil {
		return domain.Summary{}, err
	}
	if status.Unlimited {
		return domain.Summary{State: "unlimited", TierCode: status.TierCode, TierName: status.TierName}, nil
	}
	if status.Active {
		return domain.Summary{State: "active", TierCode: status.TierCode, TierName: status.TierName, ActiveUntil: status.ActiveUntil}, nil
	}
	for _, item := range status.Entitlements {
		if item.StartsAt.After(now) {
			value := item.StartsAt
			return domain.Summary{State: "scheduled", TierCode: status.TierCode, TierName: status.TierName, NextStartsAt: &value}, nil
		}
	}
	var expired sql.NullInt64
	if err = r.DB.QueryRow(`SELECT MAX(expires_at) FROM package_entitlements
	  WHERE owner_user_id=? AND expires_at<=? AND terminated_at IS NULL`, ownerID, now.UTC().UnixMilli()).Scan(&expired); err != nil {
		return domain.Summary{}, err
	}
	if expired.Valid {
		value := time.UnixMilli(expired.Int64).UTC()
		return domain.Summary{State: "expired", TierCode: status.TierCode, TierName: status.TierName, LastExpiredAt: &value}, nil
	}
	return domain.Summary{State: "none", TierCode: status.TierCode, TierName: status.TierName}, nil
}

func (r Repository) ListOffers(ownerID string, now time.Time) ([]domain.Offer, error) {
	rows, err := r.DB.Query(`SELECT o.id,o.name,o.validity_type,o.duration_days,o.fixed_expires_at,
      o.claim_start_at,o.claim_end_at,EXISTS(SELECT 1 FROM package_entitlements e
      WHERE e.offer_id=o.id AND e.owner_user_id=?),o.tier_code
      FROM package_offers o WHERE o.active=1 AND o.claim_start_at<=? AND o.claim_end_at>?
      AND (o.target_user_id IS NULL OR o.target_user_id=?) ORDER BY o.created_at,o.id`,
		ownerID, now.UTC().UnixMilli(), now.UTC().UnixMilli(), ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Offer{}
	for rows.Next() {
		item, scanErr := scanOffer(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r Repository) HasActive(ownerID string, at time.Time) (bool, error) {
	tier, unlimited, longTerm, err := resolveEffectiveTier(r.DB, ownerID, at)
	if err != nil {
		return false, err
	}
	if unlimited || longTerm || tier.TierCode == domain.TierMember || tier.TierCode == domain.TierSVIP {
		return true, nil
	}
	// Free tier grants active access automatically when its daily limit > 0.
	return tier.DailyTargetLimit > 0, nil
}
