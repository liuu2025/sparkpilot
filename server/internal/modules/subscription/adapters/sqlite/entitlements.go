package sqlite

import (
	"database/sql"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

func (r Repository) ListEntitlements(ownerID string, filter domain.EntitlementFilter, now time.Time) (domain.EntitlementPage, error) {
	nowMillis := now.UTC().UnixMilli()
	page := domain.EntitlementPage{Entitlements: []domain.Entitlement{}}
	if err := r.DB.QueryRow(`SELECT COUNT(*),
      COALESCE(SUM(CASE WHEN terminated_at IS NULL AND starts_at<=? AND expires_at>? THEN 1 ELSE 0 END),0),
      COALESCE(SUM(CASE WHEN terminated_at IS NULL AND starts_at>? THEN 1 ELSE 0 END),0),
      COALESCE(SUM(CASE WHEN terminated_at IS NULL AND expires_at<=? THEN 1 ELSE 0 END),0),
      COALESCE(SUM(CASE WHEN terminated_at IS NOT NULL THEN 1 ELSE 0 END),0)
      FROM package_entitlements WHERE owner_user_id=?`, nowMillis, nowMillis, nowMillis, nowMillis, ownerID).
		Scan(&page.Counts.All, &page.Counts.Active, &page.Counts.Scheduled, &page.Counts.Expired, &page.Counts.Terminated); err != nil {
		return domain.EntitlementPage{}, err
	}

	condition := ""
	arguments := []any{ownerID}
	switch filter.State {
	case "active":
		condition = " AND terminated_at IS NULL AND starts_at<=? AND expires_at>?"
		arguments = append(arguments, nowMillis, nowMillis)
	case "scheduled":
		condition = " AND terminated_at IS NULL AND starts_at>?"
		arguments = append(arguments, nowMillis)
	case "expired":
		condition = " AND terminated_at IS NULL AND expires_at<=?"
		arguments = append(arguments, nowMillis)
	case "terminated":
		condition = " AND terminated_at IS NOT NULL"
	}
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM package_entitlements WHERE owner_user_id=?"+condition, arguments...).Scan(&page.Total); err != nil {
		return domain.EntitlementPage{}, err
	}
	arguments = append(arguments, nowMillis, nowMillis, nowMillis, nowMillis, nowMillis, filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT id,source,COALESCE(offer_id,''),tier_code,validity_type,duration_days,
      starts_at,expires_at,created_at,terminated_at,termination_reason
      FROM package_entitlements WHERE owner_user_id=?`+condition+`
      ORDER BY
        CASE WHEN terminated_at IS NOT NULL THEN 3 WHEN starts_at<=? AND expires_at>? THEN 0 WHEN starts_at>? THEN 1 ELSE 2 END,
        CASE WHEN terminated_at IS NULL AND starts_at>? THEN starts_at END ASC,
        CASE WHEN terminated_at IS NOT NULL OR starts_at<=? THEN expires_at END DESC,
        id DESC LIMIT ? OFFSET ?`, arguments...)
	if err != nil {
		return domain.EntitlementPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := scanEntitlementHistory(rows, now)
		if scanErr != nil {
			return domain.EntitlementPage{}, scanErr
		}
		page.Entitlements = append(page.Entitlements, item)
	}
	if err = rows.Err(); err != nil {
		return domain.EntitlementPage{}, err
	}
	return page, nil
}

func scanEntitlementHistory(row rowScanner, now time.Time) (domain.Entitlement, error) {
	var item domain.Entitlement
	var days, terminated sql.NullInt64
	var start, end, created int64
	if err := row.Scan(&item.ID, &item.Source, &item.OfferID, &item.TierCode, &item.ValidityType, &days,
		&start, &end, &created, &terminated, &item.TerminationReason); err != nil {
		return domain.Entitlement{}, err
	}
	if days.Valid {
		value := int(days.Int64)
		item.DurationDays = &value
	}
	item.StartsAt = time.UnixMilli(start).UTC()
	item.ExpiresAt = time.UnixMilli(end).UTC()
	createdAt := time.UnixMilli(created).UTC()
	item.CreatedAt = &createdAt
	if terminated.Valid {
		value := time.UnixMilli(terminated.Int64).UTC()
		item.TerminatedAt = &value
		item.State = "terminated"
	} else if !now.Before(item.StartsAt) && now.Before(item.ExpiresAt) {
		item.State, item.CurrentlyActive = "active", true
	} else if now.Before(item.StartsAt) {
		item.State = "scheduled"
	} else {
		item.State = "expired"
	}
	return item, nil
}
