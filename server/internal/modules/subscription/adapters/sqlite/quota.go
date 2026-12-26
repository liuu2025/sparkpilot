package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

var shanghai, _ = time.LoadLocation("Asia/Shanghai")

func localDay(at time.Time) string { return at.In(shanghai).Format("2006-01-02") }

func (r Repository) activeQuotaLimit(q interface{ QueryRow(string, ...any) *sql.Row }, at time.Time) (int, bool, error) {
	var limit int
	err := q.QueryRow(`SELECT daily_limit FROM daily_quota_settings WHERE effective_at<=? ORDER BY effective_at DESC,id DESC LIMIT 1`, at.UTC().UnixMilli()).Scan(&limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.LegacyDailyTargetLimit, false, nil
	}
	return limit, err == nil, err
}

func (r Repository) DailyTargetUsage(ownerID, douyinUID string, at time.Time) (used, limit int, unlimited bool, err error) {
	var role string
	var lifecycle int
	err = r.DB.QueryRow(`SELECT u.role,u.account_lifecycle_no FROM platform_users u JOIN douyin_accounts a ON a.owner_user_id=u.id
	  WHERE u.id=? AND u.status='active' AND u.cancelled_at IS NULL AND a.uid=? AND a.active=1`, ownerID, douyinUID).Scan(&role, &lifecycle)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, application.ErrSubscriptionEnded
	}
	if err != nil {
		return 0, 0, false, err
	}
	tier, unlimited, _, err := resolveEffectiveTier(r.DB, ownerID, at)
	if err != nil {
		return 0, 0, false, err
	}
	_, modern, err := r.activeQuotaLimit(r.DB, at)
	if err != nil {
		return 0, 0, false, err
	}
	limit = tier.DailyTargetLimit
	if modern {
		err = r.DB.QueryRow(`SELECT selected_count FROM platform_daily_target_usage WHERE owner_user_id=? AND owner_lifecycle_no=? AND local_date=?`, ownerID, lifecycle, localDay(at)).Scan(&used)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
	} else {
		err = r.DB.QueryRow(`SELECT COALESCE(SUM(selected_count),0) FROM daily_target_usage WHERE douyin_uid=? AND local_date=?`, douyinUID, localDay(at)).Scan(&used)
	}
	return used, limit, unlimited || role == "admin", err
}

// DailyDouyinTargetUsage reports successful sends, independently of quota
// reservations (administrators do not reserve quota). Use the same run creation
// date and verified_count as the run report, including partial/aborted runs.
func (r Repository) DailyDouyinTargetUsage(ownerID, douyinUID string, at time.Time) (int, error) {
	var lifecycle int
	if err := r.DB.QueryRow(`SELECT u.account_lifecycle_no FROM platform_users u JOIN douyin_accounts a ON a.owner_user_id=u.id
	  WHERE u.id=? AND u.status='active' AND u.cancelled_at IS NULL AND a.uid=? AND a.active=1`, ownerID, douyinUID).Scan(&lifecycle); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, application.ErrSubscriptionEnded
		}
		return 0, err
	}
	local := at.In(shanghai)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, shanghai)
	var sent int
	err := r.DB.QueryRow(`SELECT COALESCE(SUM(COALESCE(json_extract(r.payload_json,'$.verified_count'),0)),0)
	  FROM automation_runs r JOIN douyin_bindings b ON b.id=r.binding_id
	  WHERE b.owner_user_id=? AND b.owner_lifecycle_no=? AND r.douyin_uid=?
	    AND r.mode='send' AND r.source<>'dry_run' AND r.created_at>=? AND r.created_at<?
	    AND EXISTS(SELECT 1 FROM douyin_bindings current_binding
	      WHERE current_binding.douyin_uid=r.douyin_uid AND current_binding.owner_user_id=b.owner_user_id
	        AND current_binding.owner_lifecycle_no=b.owner_lifecycle_no AND current_binding.ended_at IS NULL)`,
		ownerID, lifecycle, douyinUID, start.UnixMilli(), start.AddDate(0, 0, 1).UnixMilli()).Scan(&sent)
	return sent, err
}

func (r Repository) ReserveDailyTargets(ownerID, douyinUID, runID string, requested int, at time.Time) (domain.Allowance, error) {
	if requested < 0 {
		requested = 0
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.Allowance{}, err
	}
	defer tx.Rollback()
	var role string
	var lifecycle int
	if err = tx.QueryRow(`SELECT role,account_lifecycle_no FROM platform_users WHERE id=? AND status='active' AND cancelled_at IS NULL
	 AND EXISTS(SELECT 1 FROM douyin_accounts WHERE uid=? AND active=1)`, ownerID, douyinUID).Scan(&role, &lifecycle); err != nil {
		return domain.Allowance{}, err
	}
	if role == "admin" {
		return domain.Allowance{Unlimited: true, Selected: requested}, tx.Commit()
	}
	var prior domain.Allowance
	err = tx.QueryRow(`SELECT daily_limit,daily_used_before,selected_count,daily_used_after,free_used,permanent_used FROM quota_reservations WHERE run_id=?`, runID).
		Scan(&prior.Limit, &prior.UsedBefore, &prior.Selected, &prior.UsedAfter, &prior.FreeUsed, &prior.PermanentUsed)
	if err == nil {
		return prior, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return domain.Allowance{}, err
	}
	tier, _, _, err := resolveEffectiveTier(tx, ownerID, at)
	if err != nil {
		return domain.Allowance{}, err
	}
	_, modern, err := r.activeQuotaLimit(tx, at)
	if err != nil {
		return domain.Allowance{}, err
	}
	limit := tier.DailyTargetLimit
	day, used := localDay(at), 0
	if !modern {
		if err = tx.QueryRow(`SELECT COALESCE(SUM(selected_count),0) FROM daily_target_usage WHERE douyin_uid=? AND local_date=?`, douyinUID, day).Scan(&used); err != nil {
			return domain.Allowance{}, err
		}
		remaining := limit - used
		if remaining < 0 {
			remaining = 0
		}
		selected := requested
		if selected > remaining {
			selected = remaining
		}
		if selected > 0 {
			_, err = tx.Exec(`INSERT INTO daily_target_usage(owner_user_id,douyin_uid,local_date,selected_count,updated_at) VALUES(?,?,?,?,?) ON CONFLICT(owner_user_id,douyin_uid,local_date) DO UPDATE SET selected_count=selected_count+excluded.selected_count,updated_at=excluded.updated_at`, ownerID, douyinUID, day, selected, at.UTC().UnixMilli())
			if err != nil {
				return domain.Allowance{}, err
			}
		}
		_, err = tx.Exec(`INSERT INTO quota_reservations(run_id,owner_user_id,owner_lifecycle_no,douyin_uid,local_date,requested_count,selected_count,free_used,permanent_used,daily_limit,daily_used_before,daily_used_after,created_at,settlement_version,quota_model) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,1,'legacy_douyin')`, runID, ownerID, lifecycle, douyinUID, day, requested, selected, selected, 0, limit, used, used+selected, at.UTC().UnixMilli())
		if err != nil {
			return domain.Allowance{}, err
		}
		if err = tx.Commit(); err != nil {
			return domain.Allowance{}, err
		}
		return domain.Allowance{Limit: limit, UsedBefore: used, Selected: selected, UsedAfter: used + selected, FreeUsed: selected}, nil
	}
	err = tx.QueryRow(`SELECT selected_count FROM platform_daily_target_usage WHERE owner_user_id=? AND owner_lifecycle_no=? AND local_date=?`, ownerID, lifecycle, day).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err != nil {
		return domain.Allowance{}, err
	}
	freeRemaining := limit - used
	if freeRemaining < 0 {
		freeRemaining = 0
	}
	freeUsed := requested
	if freeUsed > freeRemaining {
		freeUsed = freeRemaining
	}
	var balance int
	err = tx.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id=? AND owner_lifecycle_no=?`, ownerID, lifecycle).Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		balance, err = 0, nil
	}
	if err != nil {
		return domain.Allowance{}, err
	}
	permanentUsed := requested - freeUsed
	if permanentUsed > balance {
		permanentUsed = balance
	}
	selected := freeUsed + permanentUsed
	if freeUsed > 0 {
		_, err = tx.Exec(`INSERT INTO platform_daily_target_usage(owner_user_id,owner_lifecycle_no,local_date,selected_count,updated_at) VALUES(?,?,?,?,?) ON CONFLICT(owner_user_id,owner_lifecycle_no,local_date) DO UPDATE SET selected_count=selected_count+excluded.selected_count,updated_at=excluded.updated_at`, ownerID, lifecycle, day, freeUsed, at.UTC().UnixMilli())
		if err != nil {
			return domain.Allowance{}, err
		}
	}
	if permanentUsed > 0 {
		_, err = tx.Exec(`UPDATE permanent_quota_wallets SET balance=balance-?,updated_at=? WHERE owner_user_id=? AND owner_lifecycle_no=?`, permanentUsed, at.UTC().UnixMilli(), ownerID, lifecycle)
		if err != nil {
			return domain.Allowance{}, err
		}
		_, err = tx.Exec(`INSERT INTO permanent_quota_ledger(owner_user_id,owner_lifecycle_no,change_type,delta,balance_before,balance_after,run_id,douyin_uid,created_at) VALUES(?,?,'run_reservation',?,?,?,?,?,?)`, ownerID, lifecycle, -permanentUsed, balance, balance-permanentUsed, runID, douyinUID, at.UTC().UnixMilli())
		if err != nil {
			return domain.Allowance{}, err
		}
	}
	_, err = tx.Exec(`INSERT INTO quota_reservations(run_id,owner_user_id,owner_lifecycle_no,douyin_uid,local_date,requested_count,selected_count,free_used,permanent_used,daily_limit,daily_used_before,daily_used_after,created_at,settlement_version,quota_model) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,1,'platform_account')`, runID, ownerID, lifecycle, douyinUID, day, requested, selected, freeUsed, permanentUsed, limit, used, used+freeUsed, at.UTC().UnixMilli())
	if err != nil {
		return domain.Allowance{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.Allowance{}, err
	}
	return domain.Allowance{Limit: limit, UsedBefore: used, Selected: selected, UsedAfter: used + freeUsed, FreeUsed: freeUsed, PermanentUsed: permanentUsed}, nil
}

func (r Repository) quotaStatus(ownerID string, now time.Time) (domain.QuotaStatus, error) {
	tier, _, _, err := resolveEffectiveTier(r.DB, ownerID, now)
	if err != nil {
		return domain.QuotaStatus{}, err
	}
	return r.quotaStatusWithTier(ownerID, tier, now)
}

func (r Repository) quotaStatusWithTier(ownerID string, tier domain.PlanTierConfig, now time.Time) (domain.QuotaStatus, error) {
	var lifecycle int
	if err := r.DB.QueryRow(`SELECT account_lifecycle_no FROM platform_users WHERE id=?`, ownerID).Scan(&lifecycle); err != nil {
		return domain.QuotaStatus{}, err
	}
	limit := tier.DailyTargetLimit
	q := domain.QuotaStatus{DailyLimit: limit, Model: "platform_account"}
	err := r.DB.QueryRow(`SELECT selected_count FROM platform_daily_target_usage WHERE owner_user_id=? AND owner_lifecycle_no=? AND local_date=?`, ownerID, lifecycle, localDay(now)).Scan(&q.DailyUsed)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err != nil {
		return q, err
	}
	q.DailyRemaining = limit - q.DailyUsed
	if q.DailyRemaining < 0 {
		q.DailyRemaining = 0
	}
	err = r.DB.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id=? AND owner_lifecycle_no=?`, ownerID, lifecycle).Scan(&q.PermanentRemaining)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return q, err
}

func (r Repository) ListQuotaLedger(ownerID string, limit, offset int) (domain.QuotaLedgerPage, error) {
	var lifecycle int
	if err := r.DB.QueryRow(`SELECT account_lifecycle_no FROM platform_users WHERE id=?`, ownerID).Scan(&lifecycle); err != nil {
		return domain.QuotaLedgerPage{}, err
	}
	p := domain.QuotaLedgerPage{Entries: []domain.QuotaLedgerEntry{}}
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM permanent_quota_ledger WHERE owner_user_id=? AND owner_lifecycle_no=?`, ownerID, lifecycle).Scan(&p.Total); err != nil {
		return p, err
	}
	rows, err := r.DB.Query(`SELECT id,change_type,delta,balance_before,balance_after,COALESCE(run_id,''),COALESCE(douyin_uid,''),note,created_at FROM permanent_quota_ledger WHERE owner_user_id=? AND owner_lifecycle_no=? ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, ownerID, lifecycle, limit, offset)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var v domain.QuotaLedgerEntry
		var at int64
		if err = rows.Scan(&v.ID, &v.ChangeType, &v.Delta, &v.BalanceBefore, &v.BalanceAfter, &v.RunID, &v.DouyinUID, &v.Note, &at); err != nil {
			return p, err
		}
		v.CreatedAt = time.UnixMilli(at).UTC()
		p.Entries = append(p.Entries, v)
	}
	return p, rows.Err()
}
