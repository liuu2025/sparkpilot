package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"strings"
	"time"
)

func (r Repository) GrantPermanentQuota(adminID string, input domain.QuotaGrant, now time.Time) (domain.QuotaStatus, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.QuotaStatus{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.QuotaStatus{}, err
	}
	var ownerID string
	var lifecycle int
	if err = tx.QueryRow(`SELECT id,account_lifecycle_no FROM platform_users WHERE account=? AND role='user' AND status='active' AND cancelled_at IS NULL`, input.TargetAccount).Scan(&ownerID, &lifecycle); err != nil {
		return domain.QuotaStatus{}, application.ErrInvalidPackage
	}
	var before int
	err = tx.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id=? AND owner_lifecycle_no=?`, ownerID, lifecycle).Scan(&before)
	if errors.Is(err, sql.ErrNoRows) {
		before, err = 0, nil
	}
	if err != nil {
		return domain.QuotaStatus{}, err
	}
	after := before + input.Amount
	_, err = tx.Exec(`INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES(?,?,?,?) ON CONFLICT(owner_user_id,owner_lifecycle_no) DO UPDATE SET balance=excluded.balance,updated_at=excluded.updated_at`, ownerID, lifecycle, after, now.UTC().UnixMilli())
	if err != nil {
		return domain.QuotaStatus{}, err
	}
	_, err = tx.Exec(`INSERT INTO permanent_quota_ledger(owner_user_id,owner_lifecycle_no,change_type,delta,balance_before,balance_after,admin_user_id,note,created_at) VALUES(?,?,'admin_grant',?,?,?,?,?,?)`, ownerID, lifecycle, input.Amount, before, after, adminID, input.Note, now.UTC().UnixMilli())
	if err != nil {
		return domain.QuotaStatus{}, err
	}
	_, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at) VALUES(?,'grant_permanent_quota',?,json_object('amount',?,'balance_before',?,'balance_after',?,'note',?),?)`, adminID, ownerID, input.Amount, before, after, input.Note, now.UTC().UnixMilli())
	if err != nil {
		return domain.QuotaStatus{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.QuotaStatus{}, err
	}
	return r.quotaStatus(ownerID, now)
}

func (r Repository) ListAdminQuotaLedger(adminID string, filter domain.AdminQuotaLedgerFilter) (domain.QuotaLedgerPage, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return domain.QuotaLedgerPage{}, err
	}
	conditions := []string{}
	args := []any{}
	if filter.TargetAccount != "" {
		conditions = append(conditions, `u.account LIKE ? ESCAPE '\'`)
		args = append(args, "%"+subscriptionEscapeLike(filter.TargetAccount)+"%")
	}
	if filter.GrantScope == "single" {
		conditions = append(conditions, `l.change_type='admin_grant' AND l.grant_batch_id IS NULL`)
	} else if filter.GrantScope == "bulk" {
		conditions = append(conditions, `l.change_type='admin_grant' AND l.grant_batch_id IS NOT NULL`)
	}
	condition := ""
	if len(conditions) > 0 {
		condition = " WHERE " + strings.Join(conditions, " AND ")
	}
	p := domain.QuotaLedgerPage{Entries: []domain.QuotaLedgerEntry{}}
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM permanent_quota_ledger l JOIN platform_users u ON u.id=l.owner_user_id`+condition, args...).Scan(&p.Total); err != nil {
		return p, err
	}
	args = append(args, filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT l.id,l.change_type,l.delta,l.balance_before,l.balance_after,COALESCE(l.run_id,''),COALESCE(l.douyin_uid,''),u.account,COALESCE(l.grant_batch_id,''),l.note,l.created_at FROM permanent_quota_ledger l JOIN platform_users u ON u.id=l.owner_user_id`+condition+` ORDER BY l.created_at DESC,l.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var v domain.QuotaLedgerEntry
		var at int64
		if err = rows.Scan(&v.ID, &v.ChangeType, &v.Delta, &v.BalanceBefore, &v.BalanceAfter, &v.RunID, &v.DouyinUID, &v.PlatformAccount, &v.GrantBatchID, &v.Note, &at); err != nil {
			return p, err
		}
		v.CreatedAt = time.UnixMilli(at).UTC()
		p.Entries = append(p.Entries, v)
	}
	return p, rows.Err()
}

func (r Repository) BulkQuotaGrantEstimate(adminID string) (int, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return 0, err
	}
	var count int
	err := r.DB.QueryRow(`SELECT COUNT(*) FROM platform_users WHERE role='user' AND status='active' AND cancelled_at IS NULL`).Scan(&count)
	return count, err
}

func (r Repository) BulkGrantPermanentQuota(adminID string, input domain.BulkQuotaGrant, now time.Time) (domain.BulkGrantResult, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.BulkGrantResult{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.BulkGrantResult{}, err
	}
	if input.RequestID != "" {
		var result domain.BulkGrantResult
		err = tx.QueryRow(`SELECT id,recipient_count,success_count FROM quota_grant_batches WHERE id=? AND created_by=?`, input.RequestID, adminID).Scan(&result.BatchID, &result.RecipientCount, &result.SuccessCount)
		if err == nil {
			return result, tx.Commit()
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return domain.BulkGrantResult{}, err
		}
	}
	type recipient struct {
		id        string
		lifecycle int
	}
	rows, err := tx.Query(`SELECT id,account_lifecycle_no FROM platform_users WHERE role='user' AND status='active' AND cancelled_at IS NULL ORDER BY created_seq`)
	if err != nil {
		return domain.BulkGrantResult{}, err
	}
	recipients := []recipient{}
	for rows.Next() {
		var item recipient
		if err = rows.Scan(&item.id, &item.lifecycle); err != nil {
			rows.Close()
			return domain.BulkGrantResult{}, err
		}
		recipients = append(recipients, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return domain.BulkGrantResult{}, err
	}
	batchID := input.RequestID
	if batchID == "" {
		batchID, err = randomID()
		if err != nil {
			return domain.BulkGrantResult{}, err
		}
	}
	_, err = tx.Exec(`INSERT INTO quota_grant_batches(id,amount,recipient_count,note,created_by,created_at) VALUES(?,?,?,?,?,?)`, batchID, input.Amount, len(recipients), input.Note, adminID, now.UTC().UnixMilli())
	if err != nil {
		return domain.BulkGrantResult{}, err
	}
	for _, item := range recipients {
		var before int
		err = tx.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id=? AND owner_lifecycle_no=?`, item.id, item.lifecycle).Scan(&before)
		if errors.Is(err, sql.ErrNoRows) {
			before, err = 0, nil
		}
		if err != nil {
			return domain.BulkGrantResult{}, err
		}
		after := before + input.Amount
		if _, err = tx.Exec(`INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES(?,?,?,?) ON CONFLICT(owner_user_id,owner_lifecycle_no) DO UPDATE SET balance=excluded.balance,updated_at=excluded.updated_at`, item.id, item.lifecycle, after, now.UTC().UnixMilli()); err != nil {
			return domain.BulkGrantResult{}, err
		}
		if _, err = tx.Exec(`INSERT INTO permanent_quota_ledger(owner_user_id,owner_lifecycle_no,change_type,delta,balance_before,balance_after,admin_user_id,note,created_at,grant_batch_id) VALUES(?,?,'admin_grant',?,?,?,?,?,?,?)`, item.id, item.lifecycle, input.Amount, before, after, adminID, input.Note, now.UTC().UnixMilli(), batchID); err != nil {
			return domain.BulkGrantResult{}, err
		}
	}
	if _, err = tx.Exec(`UPDATE quota_grant_batches SET success_count=? WHERE id=?`, len(recipients), batchID); err != nil {
		return domain.BulkGrantResult{}, err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at) VALUES(?,'bulk_grant_permanent_quota',json_object('batch_id',?,'amount',?,'recipient_count',?,'note',?),?)`, adminID, batchID, input.Amount, len(recipients), input.Note, now.UTC().UnixMilli()); err != nil {
		return domain.BulkGrantResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.BulkGrantResult{}, err
	}
	return domain.BulkGrantResult{BatchID: batchID, RecipientCount: len(recipients), SuccessCount: len(recipients)}, nil
}

func (r Repository) QuotaSettings(adminID string) ([]domain.DailyQuotaSetting, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return nil, err
	}
	rows, err := r.DB.Query(`SELECT daily_limit,effective_at,created_at FROM daily_quota_settings ORDER BY effective_at DESC,id DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.DailyQuotaSetting{}
	for rows.Next() {
		var v domain.DailyQuotaSetting
		var e, c int64
		if err = rows.Scan(&v.DailyLimit, &e, &c); err != nil {
			return nil, err
		}
		v.EffectiveAt = time.UnixMilli(e).UTC()
		v.CreatedAt = time.UnixMilli(c).UTC()
		out = append(out, v)
	}
	return out, rows.Err()
}

func nextShanghaiMidnight(now time.Time) time.Time {
	local := now.In(shanghai)
	return time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, shanghai).UTC()
}

func (r Repository) ScheduleDailyQuota(adminID string, limit int, effectiveMode string, now time.Time) (domain.DailyQuotaSetting, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.DailyQuotaSetting{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.DailyQuotaSetting{}, err
	}
	effective := nextShanghaiMidnight(now)
	if effectiveMode == "immediate" {
		effective = now.UTC()
	}
	_, err = tx.Exec(`DELETE FROM daily_quota_settings WHERE effective_at>?`, now.UTC().UnixMilli())
	if err != nil {
		return domain.DailyQuotaSetting{}, err
	}
	_, err = tx.Exec(`INSERT INTO daily_quota_settings(daily_limit,effective_at,created_by,created_at) VALUES(?,?,?,?)`, limit, effective.UnixMilli(), adminID, now.UTC().UnixMilli())
	if err != nil {
		return domain.DailyQuotaSetting{}, err
	}
	if effectiveMode == "immediate" {
		if _, err = tx.Exec(`UPDATE plan_tier_configs SET daily_target_limit=?,updated_at=?,updated_by=? WHERE tier_code='member'`, limit, now.UTC().UnixMilli(), adminID); err != nil {
			return domain.DailyQuotaSetting{}, err
		}
	}
	_, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at) VALUES(?,'schedule_daily_quota',json_object('daily_limit',?,'effective_at',?,'effective_mode',?),?)`, adminID, limit, effective.UnixMilli(), effectiveMode, now.UTC().UnixMilli())
	if err != nil {
		return domain.DailyQuotaSetting{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.DailyQuotaSetting{}, err
	}
	return domain.DailyQuotaSetting{DailyLimit: limit, EffectiveAt: effective, CreatedAt: now.UTC()}, nil
}

func (r Repository) BulkGrantEstimate(adminID string) (int, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return 0, err
	}
	var count int
	err := r.DB.QueryRow(`SELECT COUNT(*) FROM platform_users WHERE role='user' AND status='active' AND cancelled_at IS NULL`).Scan(&count)
	return count, err
}

func (r Repository) BulkGrant(adminID string, input domain.BulkGrant, now time.Time) (domain.BulkGrantResult, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.BulkGrantResult{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.BulkGrantResult{}, err
	}
	if input.RequestID != "" {
		var result domain.BulkGrantResult
		err = tx.QueryRow(`SELECT id,recipient_count,success_count FROM package_grant_batches WHERE id=? AND created_by=?`, input.RequestID, adminID).Scan(&result.BatchID, &result.RecipientCount, &result.SuccessCount)
		if err == nil {
			return result, tx.Commit()
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return domain.BulkGrantResult{}, err
		}
	}
	rows, err := tx.Query(`SELECT id FROM platform_users WHERE role='user' AND status='active' AND cancelled_at IS NULL ORDER BY created_seq`)
	if err != nil {
		return domain.BulkGrantResult{}, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return domain.BulkGrantResult{}, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return domain.BulkGrantResult{}, err
	}
	batchID := input.RequestID
	if batchID == "" {
		batchID, err = randomID()
		if err != nil {
			return domain.BulkGrantResult{}, err
		}
	}
	_, err = tx.Exec(`INSERT INTO package_grant_batches(id,validity_type,duration_days,fixed_expires_at,recipient_count,created_by,created_at) VALUES(?,?,?,?,?,?,?)`, batchID, input.ValidityType, nullableInt(input.DurationDays), nullableTime(input.FixedExpiresAt), len(ids), adminID, now.UTC().UnixMilli())
	if err != nil {
		return domain.BulkGrantResult{}, err
	}
	days := sql.NullInt64{}
	if input.DurationDays != nil {
		days = sql.NullInt64{Int64: int64(*input.DurationDays), Valid: true}
	}
	fixed := sql.NullInt64{}
	if input.FixedExpiresAt != nil {
		fixed = sql.NullInt64{Int64: input.FixedExpiresAt.UTC().UnixMilli(), Valid: true}
	}
	for _, id := range ids {
		item, e := insertEntitlementWithTier(tx, id, "admin_grant", "", input.TierCode, input.ValidityType, days, fixed, adminID, now)
		if e != nil {
			return domain.BulkGrantResult{}, e
		}
		_, e = tx.Exec(`UPDATE package_entitlements SET grant_batch_id=? WHERE id=?`, batchID, item.ID)
		if e != nil {
			return domain.BulkGrantResult{}, e
		}
	}
	_, err = tx.Exec(`UPDATE package_grant_batches SET success_count=? WHERE id=?`, len(ids), batchID)
	if err != nil {
		return domain.BulkGrantResult{}, err
	}
	_, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at) VALUES(?,'bulk_grant_package',json_object('batch_id',?,'recipient_count',?),?)`, adminID, batchID, len(ids), now.UTC().UnixMilli())
	if err != nil {
		return domain.BulkGrantResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.BulkGrantResult{}, err
	}
	return domain.BulkGrantResult{BatchID: batchID, RecipientCount: len(ids), SuccessCount: len(ids)}, nil
}

func (r Repository) GrantLongTerm(adminID, targetAccount, note string, now time.Time) (domain.LongTermAuthorization, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.LongTermAuthorization{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.LongTermAuthorization{}, err
	}
	var owner string
	var lifecycle int
	if err = tx.QueryRow(`SELECT id,account_lifecycle_no FROM platform_users WHERE account=? AND role='user' AND status='active' AND cancelled_at IS NULL`, targetAccount).Scan(&owner, &lifecycle); err != nil {
		return domain.LongTermAuthorization{}, application.ErrInvalidPackage
	}
	res, err := tx.Exec(`INSERT INTO long_term_authorizations(owner_user_id,owner_lifecycle_no,granted_by,granted_at,note) VALUES(?,?,?,?,?)`, owner, lifecycle, adminID, now.UTC().UnixMilli(), note)
	if isUnique(err) {
		return domain.LongTermAuthorization{}, application.ErrInvalidPackage
	}
	if err != nil {
		return domain.LongTermAuthorization{}, err
	}
	id, _ := res.LastInsertId()
	_, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at) VALUES(?,'grant_long_term_authorization',?,json_object('authorization_id',?,'note',?),?)`, adminID, owner, id, note, now.UTC().UnixMilli())
	if err != nil {
		return domain.LongTermAuthorization{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.LongTermAuthorization{}, err
	}
	return domain.LongTermAuthorization{ID: id, PlatformAccount: targetAccount, LifecycleNo: lifecycle, GrantedAt: now.UTC(), State: "active", Note: note}, nil
}

func (r Repository) ListLongTerm(adminID string, filter domain.LongTermAuthorizationFilter) (domain.LongTermAuthorizationPage, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return domain.LongTermAuthorizationPage{}, err
	}
	stateExpr := `CASE WHEN l.revoked_at IS NOT NULL THEN 'revoked' WHEN l.owner_lifecycle_no=u.account_lifecycle_no AND u.status='active' AND u.cancelled_at IS NULL THEN 'active' ELSE 'superseded' END`
	conditions := []string{}
	args := []any{}
	if filter.Query != "" {
		conditions = append(conditions, `u.account LIKE ? ESCAPE '\'`)
		args = append(args, "%"+subscriptionEscapeLike(filter.Query)+"%")
	}
	if filter.State != "" {
		conditions = append(conditions, stateExpr+`=?`)
		args = append(args, filter.State)
	}
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	page := domain.LongTermAuthorizationPage{Authorizations: []domain.LongTermAuthorization{}}
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM long_term_authorizations l JOIN platform_users u ON u.id=l.owner_user_id`+where, args...).Scan(&page.Total); err != nil {
		return page, err
	}
	args = append(args, filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT l.id,u.account,l.owner_lifecycle_no,l.granted_at,l.revoked_at,`+stateExpr+`,l.note,l.revocation_reason FROM long_term_authorizations l JOIN platform_users u ON u.id=l.owner_user_id`+where+` ORDER BY l.granted_at DESC,l.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var item domain.LongTermAuthorization
		var granted int64
		var revoked sql.NullInt64
		if err = rows.Scan(&item.ID, &item.PlatformAccount, &item.LifecycleNo, &granted, &revoked, &item.State, &item.Note, &item.RevocationReason); err != nil {
			return page, err
		}
		item.GrantedAt = time.UnixMilli(granted).UTC()
		if revoked.Valid {
			value := time.UnixMilli(revoked.Int64).UTC()
			item.RevokedAt = &value
		}
		page.Authorizations = append(page.Authorizations, item)
	}
	return page, rows.Err()
}

func (r Repository) RevokeLongTerm(adminID, targetAccount, reason string, now time.Time) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return err
	}
	var owner string
	var lifecycle int
	if err = tx.QueryRow(`SELECT id,account_lifecycle_no FROM platform_users WHERE account=?`, targetAccount).Scan(&owner, &lifecycle); err != nil {
		return application.ErrInvalidPackage
	}
	res, err := tx.Exec(`UPDATE long_term_authorizations SET revoked_by=?,revoked_at=?,revocation_reason=? WHERE owner_user_id=? AND owner_lifecycle_no=? AND revoked_at IS NULL`, adminID, now.UTC().UnixMilli(), reason, owner, lifecycle)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return application.ErrInvalidPackage
	}
	_, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at) VALUES(?,'revoke_long_term_authorization',?,json_object('reason',?),?)`, adminID, owner, reason, now.UTC().UnixMilli())
	if err != nil {
		return err
	}
	return tx.Commit()
}
