package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"strings"
	"time"
)

func (r Repository) ListAdminOffers(adminID string, filter domain.AdminOfferFilter, now time.Time) (domain.AdminOfferPage, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.AdminOfferPage{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.AdminOfferPage{}, err
	}
	condition, arguments := adminOfferCondition(filter, now)
	var page domain.AdminOfferPage
	if err = tx.QueryRow("SELECT COUNT(*) FROM package_offers o LEFT JOIN platform_users target ON target.id=o.target_user_id WHERE "+condition, arguments...).Scan(&page.Total); err != nil {
		return domain.AdminOfferPage{}, err
	}
	rows, err := tx.Query(`SELECT o.id,o.name,o.validity_type,o.duration_days,o.fixed_expires_at,
      o.claim_start_at,o.claim_end_at,COALESCE(target.account,''),o.active,
      (SELECT COUNT(*) FROM package_entitlements e WHERE e.offer_id=o.id),creator.account,o.created_at,
      o.withdrawn_at,COALESCE(withdrawer.account,''),o.withdrawal_reason
      FROM package_offers o
      LEFT JOIN platform_users target ON target.id=o.target_user_id
      JOIN platform_users creator ON creator.id=o.created_by
      LEFT JOIN platform_users withdrawer ON withdrawer.id=o.withdrawn_by
      WHERE `+condition+` ORDER BY o.created_at DESC,o.id DESC LIMIT ? OFFSET ?`,
		append(arguments, filter.Limit, filter.Offset)...)
	if err != nil {
		return domain.AdminOfferPage{}, err
	}
	defer rows.Close()
	page.Offers = []domain.AdminOffer{}
	for rows.Next() {
		item, scanErr := scanAdminOffer(rows, now)
		if scanErr != nil {
			return domain.AdminOfferPage{}, scanErr
		}
		page.Offers = append(page.Offers, item)
	}
	if err = rows.Err(); err != nil {
		return domain.AdminOfferPage{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.AdminOfferPage{}, err
	}
	return page, nil
}

func adminOfferCondition(filter domain.AdminOfferFilter, now time.Time) (string, []any) {
	conditions := []string{"1=1"}
	arguments := []any{}
	if filter.Query != "" {
		pattern := "%" + subscriptionEscapeLike(filter.Query) + "%"
		conditions = append(conditions, `o.name LIKE ? ESCAPE '\'`)
		arguments = append(arguments, pattern)
	}
	if filter.TargetAccount != "" {
		conditions = append(conditions, "target.account LIKE ? ESCAPE '\\'")
		arguments = append(arguments, "%"+subscriptionEscapeLike(filter.TargetAccount)+"%")
	}
	nowMillis := now.UTC().UnixMilli()
	switch filter.Status {
	case "scheduled":
		conditions = append(conditions, "o.active=1 AND o.claim_start_at>?")
		arguments = append(arguments, nowMillis)
	case "claiming":
		conditions = append(conditions, "o.active=1 AND o.claim_start_at<=? AND o.claim_end_at>?")
		arguments = append(arguments, nowMillis, nowMillis)
	case "ended":
		conditions = append(conditions, "o.active=1 AND o.claim_end_at<=?")
		arguments = append(arguments, nowMillis)
	case "withdrawn":
		conditions = append(conditions, "o.active=0")
	}
	return strings.Join(conditions, " AND "), arguments
}

func (r Repository) AdminOffer(adminID, offerID string, now time.Time) (domain.AdminOffer, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.AdminOffer{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.AdminOffer{}, err
	}
	item, err := queryAdminOffer(tx, offerID, now)
	if err != nil {
		return domain.AdminOffer{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.AdminOffer{}, err
	}
	return item, nil
}

func queryAdminOffer(tx *sql.Tx, offerID string, now time.Time) (domain.AdminOffer, error) {
	item, err := scanAdminOffer(tx.QueryRow(`SELECT o.id,o.name,o.validity_type,o.duration_days,o.fixed_expires_at,
      o.claim_start_at,o.claim_end_at,COALESCE(target.account,''),o.active,
      (SELECT COUNT(*) FROM package_entitlements e WHERE e.offer_id=o.id),creator.account,o.created_at,
      o.withdrawn_at,COALESCE(withdrawer.account,''),o.withdrawal_reason
      FROM package_offers o
      LEFT JOIN platform_users target ON target.id=o.target_user_id
      JOIN platform_users creator ON creator.id=o.created_by
      LEFT JOIN platform_users withdrawer ON withdrawer.id=o.withdrawn_by WHERE o.id=?`, offerID), now)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AdminOffer{}, application.ErrOfferNotFound
	}
	return item, err
}

func scanAdminOffer(row rowScanner, now time.Time) (domain.AdminOffer, error) {
	var item domain.AdminOffer
	var days, fixed, withdrawn sql.NullInt64
	var start, end, created int64
	if err := row.Scan(&item.ID, &item.Name, &item.ValidityType, &days, &fixed, &start, &end,
		&item.TargetAccount, &item.Active, &item.ClaimCount, &item.CreatedByAccount, &created,
		&withdrawn, &item.WithdrawnByAccount, &item.WithdrawalReason); err != nil {
		return domain.AdminOffer{}, err
	}
	if days.Valid {
		value := int(days.Int64)
		item.DurationDays = &value
	}
	if fixed.Valid {
		value := time.UnixMilli(fixed.Int64).UTC()
		item.FixedExpiresAt = &value
	}
	item.ClaimStartAt, item.ClaimEndAt = time.UnixMilli(start).UTC(), time.UnixMilli(end).UTC()
	item.CreatedAt = time.UnixMilli(created).UTC()
	if withdrawn.Valid {
		value := time.UnixMilli(withdrawn.Int64).UTC()
		item.WithdrawnAt = &value
	}
	switch {
	case !item.Active:
		item.State = "withdrawn"
	case now.Before(item.ClaimStartAt):
		item.State = "scheduled"
	case !now.Before(item.ClaimEndAt):
		item.State = "ended"
	default:
		item.State = "claiming"
	}
	return item, nil
}

func (r Repository) ListOfferClaims(adminID, offerID string, filter domain.OfferClaimFilter, now time.Time) (domain.OfferClaimPage, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.OfferClaimPage{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.OfferClaimPage{}, err
	}
	var exists int
	if err = tx.QueryRow("SELECT COUNT(*) FROM package_offers WHERE id=?", offerID).Scan(&exists); err != nil {
		return domain.OfferClaimPage{}, err
	}
	if exists == 0 {
		return domain.OfferClaimPage{}, application.ErrOfferNotFound
	}
	condition, arguments := entitlementCondition(filter.Query, filter.State, now)
	arguments = append([]any{offerID}, arguments...)
	page := domain.OfferClaimPage{Claims: []domain.OfferClaim{}}
	if err = tx.QueryRow(`SELECT COUNT(*) FROM package_entitlements e JOIN platform_users u ON u.id=e.owner_user_id
      WHERE e.offer_id=?`+condition, arguments...).Scan(&page.Total); err != nil {
		return domain.OfferClaimPage{}, err
	}
	queryArguments := append(append([]any{}, arguments...), filter.Limit, filter.Offset)
	rows, err := tx.Query(`SELECT e.id,e.source,COALESCE(e.offer_id,''),e.validity_type,e.duration_days,e.starts_at,e.expires_at,
      e.created_at,e.terminated_at,e.termination_reason,u.account,u.account_lifecycle_no
      FROM package_entitlements e JOIN platform_users u ON u.id=e.owner_user_id
      WHERE e.offer_id=?`+condition+`
      ORDER BY e.created_at DESC,e.id DESC LIMIT ? OFFSET ?`, queryArguments...)
	if err != nil {
		return domain.OfferClaimPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := scanAdminEntitlement(rows, now)
		if scanErr != nil {
			return domain.OfferClaimPage{}, scanErr
		}
		page.Claims = append(page.Claims, domain.OfferClaim{Entitlement: item.Entitlement, PlatformAccount: item.PlatformAccount, LifecycleNo: item.LifecycleNo})
	}
	if err = rows.Err(); err != nil {
		return domain.OfferClaimPage{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.OfferClaimPage{}, err
	}
	return page, nil
}

func (r Repository) RenameOffer(adminID, offerID, name string, now time.Time) (domain.AdminOffer, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.AdminOffer{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.AdminOffer{}, err
	}
	var oldName string
	var targetID sql.NullString
	if err = tx.QueryRow("SELECT name,target_user_id FROM package_offers WHERE id=?", offerID).Scan(&oldName, &targetID); errors.Is(err, sql.ErrNoRows) {
		return domain.AdminOffer{}, application.ErrOfferNotFound
	} else if err != nil {
		return domain.AdminOffer{}, err
	}
	if _, err = tx.Exec("UPDATE package_offers SET name=? WHERE id=?", name, offerID); err != nil {
		return domain.AdminOffer{}, err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at)
      VALUES(?,'rename_package_offer',?,json_object('offer_id',?,'previous_name',?,'name',?),?)`,
		adminID, nullableNullString(targetID), offerID, oldName, name, now.UTC().UnixMilli()); err != nil {
		return domain.AdminOffer{}, err
	}
	item, err := queryAdminOffer(tx, offerID, now)
	if err != nil {
		return domain.AdminOffer{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.AdminOffer{}, err
	}
	return item, nil
}

func (r Repository) WithdrawOffer(adminID, offerID, reason string, now time.Time) (domain.AdminOffer, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.AdminOffer{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.AdminOffer{}, err
	}
	var targetID sql.NullString
	var active bool
	var claimEnd int64
	if err = tx.QueryRow("SELECT target_user_id,active,claim_end_at FROM package_offers WHERE id=?", offerID).Scan(&targetID, &active, &claimEnd); errors.Is(err, sql.ErrNoRows) {
		return domain.AdminOffer{}, application.ErrOfferNotFound
	} else if err != nil {
		return domain.AdminOffer{}, err
	}
	if !active {
		return domain.AdminOffer{}, application.ErrOfferWithdrawn
	}
	if claimEnd <= now.UTC().UnixMilli() {
		return domain.AdminOffer{}, application.ErrOfferEnded
	}
	var claimCount int
	if err = tx.QueryRow("SELECT COUNT(*) FROM package_entitlements WHERE offer_id=?", offerID).Scan(&claimCount); err != nil {
		return domain.AdminOffer{}, err
	}
	if _, err = tx.Exec(`UPDATE package_offers SET active=0,withdrawn_at=?,withdrawn_by=?,withdrawal_reason=? WHERE id=? AND active=1`,
		now.UTC().UnixMilli(), adminID, reason, offerID); err != nil {
		return domain.AdminOffer{}, err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at)
      VALUES(?,'withdraw_package_offer',?,json_object('offer_id',?,'claim_count',?,'reason',?),?)`,
		adminID, nullableNullString(targetID), offerID, claimCount, reason, now.UTC().UnixMilli()); err != nil {
		return domain.AdminOffer{}, err
	}
	item, err := queryAdminOffer(tx, offerID, now)
	if err != nil {
		return domain.AdminOffer{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.AdminOffer{}, err
	}
	return item, nil
}

func (r Repository) ListAdminEntitlements(adminID string, filter domain.AdminEntitlementFilter, now time.Time) (domain.AdminEntitlementPage, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.AdminEntitlementPage{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.AdminEntitlementPage{}, err
	}
	condition, arguments := entitlementCondition(filter.Query, filter.State, now)
	if filter.Source != "" {
		condition += " AND e.source=?"
		arguments = append(arguments, filter.Source)
	}
	page := domain.AdminEntitlementPage{Entitlements: []domain.AdminEntitlement{}}
	if err = tx.QueryRow(`SELECT COUNT(*) FROM package_entitlements e JOIN platform_users u ON u.id=e.owner_user_id
      WHERE 1=1`+condition, arguments...).Scan(&page.Total); err != nil {
		return domain.AdminEntitlementPage{}, err
	}
	arguments = append(arguments, filter.Limit, filter.Offset)
	rows, err := tx.Query(`SELECT e.id,e.source,COALESCE(e.offer_id,''),e.validity_type,e.duration_days,e.starts_at,e.expires_at,
      e.created_at,e.terminated_at,e.termination_reason,u.account,u.account_lifecycle_no,
      COALESCE(o.name,''),COALESCE(g.account,'')
      FROM package_entitlements e JOIN platform_users u ON u.id=e.owner_user_id
      LEFT JOIN package_offers o ON o.id=e.offer_id LEFT JOIN platform_users g ON g.id=e.granted_by
      WHERE 1=1`+condition+` ORDER BY e.created_at DESC,e.id DESC LIMIT ? OFFSET ?`, arguments...)
	if err != nil {
		return domain.AdminEntitlementPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := scanAdminEntitlementFull(rows, now)
		if scanErr != nil {
			return domain.AdminEntitlementPage{}, scanErr
		}
		page.Entitlements = append(page.Entitlements, item)
	}
	if err = rows.Err(); err != nil {
		return domain.AdminEntitlementPage{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.AdminEntitlementPage{}, err
	}
	return page, nil
}

func entitlementCondition(query, state string, now time.Time) (string, []any) {
	condition := ""
	arguments := []any{}
	if query != "" {
		pattern := "%" + subscriptionEscapeLike(query) + "%"
		condition += ` AND u.account LIKE ? ESCAPE '\'`
		arguments = append(arguments, pattern)
	}
	nowMillis := now.UTC().UnixMilli()
	switch state {
	case "active":
		condition += " AND e.terminated_at IS NULL AND e.starts_at<=? AND e.expires_at>?"
		arguments = append(arguments, nowMillis, nowMillis)
	case "scheduled":
		condition += " AND e.terminated_at IS NULL AND e.starts_at>?"
		arguments = append(arguments, nowMillis)
	case "expired":
		condition += " AND e.terminated_at IS NULL AND e.expires_at<=?"
		arguments = append(arguments, nowMillis)
	case "terminated":
		condition += " AND e.terminated_at IS NOT NULL"
	}
	return condition, arguments
}

func scanAdminEntitlement(row rowScanner, now time.Time) (domain.AdminEntitlement, error) {
	var item domain.AdminEntitlement
	var days, terminated sql.NullInt64
	var start, end, created int64
	if err := row.Scan(&item.ID, &item.Source, &item.OfferID, &item.ValidityType, &days,
		&start, &end, &created, &terminated, &item.TerminationReason, &item.PlatformAccount, &item.LifecycleNo); err != nil {
		return domain.AdminEntitlement{}, err
	}
	fillAdminEntitlement(&item, days, terminated, start, end, created, now)
	return item, nil
}

func scanAdminEntitlementFull(row rowScanner, now time.Time) (domain.AdminEntitlement, error) {
	var item domain.AdminEntitlement
	var days, terminated sql.NullInt64
	var start, end, created int64
	if err := row.Scan(&item.ID, &item.Source, &item.OfferID, &item.ValidityType, &days,
		&start, &end, &created, &terminated, &item.TerminationReason, &item.PlatformAccount, &item.LifecycleNo,
		&item.OfferName, &item.GrantedByAccount); err != nil {
		return domain.AdminEntitlement{}, err
	}
	fillAdminEntitlement(&item, days, terminated, start, end, created, now)
	return item, nil
}

func fillAdminEntitlement(item *domain.AdminEntitlement, days, terminated sql.NullInt64, start, end, created int64, now time.Time) {
	if days.Valid {
		value := int(days.Int64)
		item.DurationDays = &value
	}
	item.StartsAt, item.ExpiresAt = time.UnixMilli(start).UTC(), time.UnixMilli(end).UTC()
	createdAt := time.UnixMilli(created).UTC()
	item.CreatedAt = &createdAt
	if terminated.Valid {
		value := time.UnixMilli(terminated.Int64).UTC()
		item.TerminatedAt, item.State = &value, "terminated"
	} else if now.Before(item.StartsAt) {
		item.State = "scheduled"
	} else if !now.Before(item.ExpiresAt) {
		item.State = "expired"
	} else {
		item.State, item.CurrentlyActive = "active", true
	}
}

func subscriptionEscapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

func nullableNullString(value sql.NullString) any {
	if !value.Valid {
		return nil
	}
	return value.String
}
