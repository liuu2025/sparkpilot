package sqlite

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

type rowScanner interface{ Scan(...any) error }

func scanOffer(row rowScanner) (domain.Offer, error) {
	var item domain.Offer
	var days, fixed sql.NullInt64
	var start, end int64
	err := row.Scan(&item.ID, &item.Name, &item.ValidityType, &days, &fixed, &start, &end, &item.Claimed, &item.TierCode)
	if days.Valid {
		value := int(days.Int64)
		item.DurationDays = &value
	}
	if fixed.Valid {
		value := time.UnixMilli(fixed.Int64).UTC()
		item.FixedExpiresAt = &value
	}
	item.ClaimStartAt, item.ClaimEndAt = time.UnixMilli(start).UTC(), time.UnixMilli(end).UTC()
	return item, err
}

func scanEntitlement(row rowScanner, now time.Time) (domain.Entitlement, error) {
	var item domain.Entitlement
	var days sql.NullInt64
	var start, end int64
	err := row.Scan(&item.ID, &item.Source, &item.OfferID, &item.ValidityType, &days, &start, &end, &item.TierCode)
	if days.Valid {
		value := int(days.Int64)
		item.DurationDays = &value
	}
	item.StartsAt, item.ExpiresAt = time.UnixMilli(start).UTC(), time.UnixMilli(end).UTC()
	item.CurrentlyActive = !now.Before(item.StartsAt) && now.Before(item.ExpiresAt)
	return item, err
}

func insertEntitlement(tx *sql.Tx, ownerID, source, offerID, kind string, days, fixed sql.NullInt64, grantedBy string, now time.Time) (domain.Entitlement, error) {
	return insertEntitlementWithTier(tx, ownerID, source, offerID, domain.TierMember, kind, days, fixed, grantedBy, now)
}

func insertEntitlementWithTier(tx *sql.Tx, ownerID, source, offerID, tierCode, kind string, days, fixed sql.NullInt64, grantedBy string, now time.Time) (domain.Entitlement, error) {
	tier, ok := domain.NormalizePaidTier(tierCode)
	if !ok {
		return domain.Entitlement{}, application.ErrInvalidPackage
	}
	if source == "admin_grant" {
		if err := tierExistsAndEnabled(tx, tier); err != nil {
			return domain.Entitlement{}, err
		}
	}
	start := now.UTC()
	end := time.Time{}
	if kind == "duration" {
		var latest sql.NullInt64
		if err := tx.QueryRow(`SELECT MAX(expires_at) FROM package_entitlements
          WHERE owner_user_id=? AND tier_code=? AND validity_type='duration' AND terminated_at IS NULL`, ownerID, tier).Scan(&latest); err != nil {
			return domain.Entitlement{}, err
		}
		if latest.Valid && time.UnixMilli(latest.Int64).After(start) {
			start = time.UnixMilli(latest.Int64).UTC()
		}
		end = start.AddDate(0, 0, int(days.Int64))
	} else {
		end = time.UnixMilli(fixed.Int64).UTC()
		if !end.After(start) {
			return domain.Entitlement{}, application.ErrInvalidPackage
		}
	}
	result, err := tx.Exec(`INSERT INTO package_entitlements(owner_user_id,source,offer_id,tier_code,validity_type,
      duration_days,starts_at,expires_at,granted_by,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, ownerID, source,
		nullableString(offerID), tier, kind, nullableNullInt(days), start.UnixMilli(), end.UnixMilli(), nullableString(grantedBy), now.UTC().UnixMilli())
	if err != nil {
		if contains(err.Error(), "hub_redemption_pending") {
			return domain.Entitlement{}, application.ErrHubPending
		}
		return domain.Entitlement{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Entitlement{}, err
	}
	item := domain.Entitlement{ID: id, Source: source, TierCode: tier, OfferID: offerID, ValidityType: kind, StartsAt: start, ExpiresAt: end,
		CurrentlyActive: !now.Before(start) && now.Before(end)}
	if days.Valid {
		value := int(days.Int64)
		item.DurationDays = &value
	}
	return item, nil
}

func requireAdmin(tx *sql.Tx, userID string) error {
	var role, status string
	if err := tx.QueryRow("SELECT role,status FROM platform_users WHERE id=?", userID).Scan(&role, &status); err != nil || role != "admin" || status != "active" {
		return application.ErrAdminRequired
	}
	return nil
}

func randomID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func isUnique(err error) bool { return err != nil && contains(err.Error(), "UNIQUE constraint failed") }
func contains(value, target string) bool {
	for i := 0; i+len(target) <= len(value); i++ {
		if value[i:i+len(target)] == target {
			return true
		}
	}
	return false
}
func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
func nullableInt(value *int) any {
	if value == nil {
		return nil
	}
	return *value
}
func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC().UnixMilli()
}
func nullableNullInt(value sql.NullInt64) any {
	if !value.Valid {
		return nil
	}
	return value.Int64
}
