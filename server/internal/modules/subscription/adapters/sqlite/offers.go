package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

func (r Repository) Claim(ownerID, offerID string, now time.Time) (domain.Entitlement, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.Entitlement{}, err
	}
	defer tx.Rollback()
	var kind, tierCode string
	var days, fixed sql.NullInt64
	err = tx.QueryRow(`SELECT validity_type,duration_days,fixed_expires_at,tier_code FROM package_offers
      WHERE id=? AND active=1 AND claim_start_at<=? AND claim_end_at>?
      AND (target_user_id IS NULL OR target_user_id=?)`, offerID, now.UTC().UnixMilli(), now.UTC().UnixMilli(), ownerID).
		Scan(&kind, &days, &fixed, &tierCode)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Entitlement{}, application.ErrOfferNotFound
	}
	if err != nil {
		return domain.Entitlement{}, err
	}
	item, err := insertEntitlementWithTier(tx, ownerID, "offer_claim", offerID, tierCode, kind, days, fixed, "", now)
	if err != nil {
		if isUnique(err) {
			return domain.Entitlement{}, application.ErrAlreadyClaimed
		}
		return domain.Entitlement{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.Entitlement{}, err
	}
	return item, nil
}

func (r Repository) CreateOffer(adminID string, input domain.CreateOffer, now time.Time) (domain.Offer, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.Offer{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.Offer{}, err
	}
	var targetID any
	if input.TargetAccount != "" {
		var id string
		if err = tx.QueryRow("SELECT id FROM platform_users WHERE account=?", input.TargetAccount).Scan(&id); err != nil {
			return domain.Offer{}, application.ErrInvalidPackage
		}
		targetID = id
	}
	id, err := randomID()
	if err != nil {
		return domain.Offer{}, err
	}
	tier, ok := domain.NormalizePaidTier(input.TierCode)
	if !ok {
		return domain.Offer{}, application.ErrInvalidPackage
	}
	if err = tierExistsAndEnabled(tx, tier); err != nil {
		return domain.Offer{}, err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at)
	  VALUES(?,'create_package_offer',?,json_object('offer_id',?,'name',?,'tier_code',?,'validity_type',?,'claim_start_at',?,'claim_end_at',?),?)`,
		adminID, targetID, id, input.Name, tier, input.ValidityType, input.ClaimStartAt.UTC().UnixMilli(), input.ClaimEndAt.UTC().UnixMilli(), now.UTC().UnixMilli()); err != nil {
		return domain.Offer{}, err
	}
	_, err = tx.Exec(`INSERT INTO package_offers(id,name,tier_code,validity_type,duration_days,fixed_expires_at,
      claim_start_at,claim_end_at,target_user_id,created_by,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		id, input.Name, tier, input.ValidityType, nullableInt(input.DurationDays), nullableTime(input.FixedExpiresAt),
		input.ClaimStartAt.UTC().UnixMilli(), input.ClaimEndAt.UTC().UnixMilli(), targetID, adminID, now.UTC().UnixMilli())
	if err != nil {
		return domain.Offer{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.Offer{}, err
	}
	return domain.Offer{ID: id, Name: input.Name, TierCode: tier, ValidityType: input.ValidityType, DurationDays: input.DurationDays,
		FixedExpiresAt: input.FixedExpiresAt, ClaimStartAt: input.ClaimStartAt.UTC(), ClaimEndAt: input.ClaimEndAt.UTC()}, nil
}

func (r Repository) Grant(adminID string, input domain.DirectGrant, now time.Time) (domain.Entitlement, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.Entitlement{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.Entitlement{}, err
	}
	var ownerID string
	if err = tx.QueryRow("SELECT id FROM platform_users WHERE account=? AND status='active' AND cancelled_at IS NULL", input.TargetAccount).Scan(&ownerID); err != nil {
		return domain.Entitlement{}, application.ErrInvalidPackage
	}
	days := sql.NullInt64{}
	if input.DurationDays != nil {
		days = sql.NullInt64{Int64: int64(*input.DurationDays), Valid: true}
	}
	fixed := sql.NullInt64{}
	if input.FixedExpiresAt != nil {
		fixed = sql.NullInt64{Int64: input.FixedExpiresAt.UTC().UnixMilli(), Valid: true}
	}
	item, err := insertEntitlementWithTier(tx, ownerID, "admin_grant", "", input.TierCode, input.ValidityType, days, fixed, adminID, now)
	if err != nil {
		return domain.Entitlement{}, err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at)
	  VALUES(?,'grant_package',?,json_object('entitlement_id',?,'target_account',?,'validity_type',?,'starts_at',?,'expires_at',?),?)`,
		adminID, ownerID, item.ID, input.TargetAccount, input.ValidityType, item.StartsAt.UnixMilli(), item.ExpiresAt.UnixMilli(), now.UTC().UnixMilli()); err != nil {
		return domain.Entitlement{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.Entitlement{}, err
	}
	return item, nil
}
