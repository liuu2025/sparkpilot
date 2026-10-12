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
	var role string
	if err := r.DB.QueryRow("SELECT role FROM platform_users WHERE id=?", ownerID).Scan(&role); err != nil {
		return domain.Status{}, err
	}
	quota, err := r.quotaStatus(ownerID, now)
	if err != nil {
		return domain.Status{}, err
	}
	limit := quota.DailyLimit
	status := domain.Status{Unlimited: role == "admin", DailyTargetLimit: &limit, Entitlements: []domain.Entitlement{}, Quota: quota}
	if status.Unlimited {
		status.Active, status.DailyTargetLimit = true, nil
	}
	rows, err := r.DB.Query(`SELECT id,source,COALESCE(offer_id,''),validity_type,duration_days,starts_at,expires_at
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
	if role != "admin" {
		var lifecycle int
		if err = r.DB.QueryRow(`SELECT account_lifecycle_no FROM platform_users WHERE id=?`, ownerID).Scan(&lifecycle); err != nil {
			return domain.Status{}, err
		}
		if err = r.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM long_term_authorizations WHERE owner_user_id=? AND owner_lifecycle_no=? AND revoked_at IS NULL)`, ownerID, lifecycle).Scan(&status.LongTermAuthorized); err != nil {
			return domain.Status{}, err
		}
		if status.LongTermAuthorized {
			status.Active = true
		}
	}
	if status.Active && !status.Unlimited {
		coverageEnd := now.UTC()
		for _, item := range status.Entitlements {
			if !item.StartsAt.After(coverageEnd) && item.ExpiresAt.After(coverageEnd) {
				coverageEnd = item.ExpiresAt
			}
		}
		status.ActiveUntil = &coverageEnd
	}
	return status, nil
}

func (r Repository) Summary(ownerID string, now time.Time) (domain.Summary, error) {
	status, err := r.Status(ownerID, now)
	if err != nil {
		return domain.Summary{}, err
	}
	if status.Unlimited {
		return domain.Summary{State: "unlimited"}, nil
	}
	if status.Active {
		return domain.Summary{State: "active", ActiveUntil: status.ActiveUntil}, nil
	}
	for _, item := range status.Entitlements {
		if item.StartsAt.After(now) {
			value := item.StartsAt
			return domain.Summary{State: "scheduled", NextStartsAt: &value}, nil
		}
	}
	var expired sql.NullInt64
	if err = r.DB.QueryRow(`SELECT MAX(expires_at) FROM package_entitlements
	  WHERE owner_user_id=? AND expires_at<=? AND terminated_at IS NULL`, ownerID, now.UTC().UnixMilli()).Scan(&expired); err != nil {
		return domain.Summary{}, err
	}
	if expired.Valid {
		value := time.UnixMilli(expired.Int64).UTC()
		return domain.Summary{State: "expired", LastExpiredAt: &value}, nil
	}
	return domain.Summary{State: "none"}, nil
}

func (r Repository) ListOffers(ownerID string, now time.Time) ([]domain.Offer, error) {
	rows, err := r.DB.Query(`SELECT o.id,o.name,o.validity_type,o.duration_days,o.fixed_expires_at,
      o.claim_start_at,o.claim_end_at,EXISTS(SELECT 1 FROM package_entitlements e
      WHERE e.offer_id=o.id AND e.owner_user_id=?)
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
	var role string
	var lifecycle int
	if err := r.DB.QueryRow("SELECT role,account_lifecycle_no FROM platform_users WHERE id=?", ownerID).Scan(&role, &lifecycle); err != nil {
		return false, err
	}
	if role == "admin" {
		return true, nil
	}
	var active bool
	err := r.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM package_entitlements
	  WHERE owner_user_id=? AND starts_at<=? AND expires_at>? AND terminated_at IS NULL)
	  OR EXISTS(SELECT 1 FROM long_term_authorizations WHERE owner_user_id=? AND owner_lifecycle_no=? AND revoked_at IS NULL)`, ownerID, at.UTC().UnixMilli(), at.UTC().UnixMilli(), ownerID, lifecycle).Scan(&active)
	return active, err
}
