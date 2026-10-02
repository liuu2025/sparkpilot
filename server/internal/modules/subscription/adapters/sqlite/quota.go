package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

func (r Repository) DailyTargetUsage(ownerID, douyinUID string, at time.Time) (used, limit int, unlimited bool, err error) {
	var role string
	err = r.DB.QueryRow(`SELECT u.role FROM platform_users u JOIN douyin_accounts a ON a.owner_user_id=u.id
	  WHERE u.id=? AND u.status='active' AND a.uid=? AND a.active=1`, ownerID, douyinUID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, application.ErrSubscriptionEnded
	}
	if err != nil {
		return 0, 0, false, err
	}
	location, _ := time.LoadLocation("Asia/Shanghai")
	localDate := at.In(location).Format("2006-01-02")
	err = r.DB.QueryRow(`SELECT COALESCE(SUM(selected_count),0) FROM daily_target_usage
	  WHERE douyin_uid=? AND local_date=?`, douyinUID, localDate).Scan(&used)
	return used, domain.DailyTargetLimit, role == "admin", err
}

func (r Repository) ReserveDailyTargets(ownerID, douyinUID string, requested int, at time.Time) (domain.Allowance, error) {
	if requested < 0 {
		requested = 0
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.Allowance{}, err
	}
	defer tx.Rollback()
	var role string
	// The job owner is frozen when the task starts. Ownership may be transferred
	// while that job is running, so quota reservation must not abort the already
	// running task merely because the account now has a different owner.
	if err = tx.QueryRow(`SELECT u.role FROM platform_users u
	  WHERE u.id=? AND EXISTS(SELECT 1 FROM douyin_accounts a WHERE a.uid=? AND a.active=1)`,
		ownerID, douyinUID).Scan(&role); err != nil {
		return domain.Allowance{}, err
	}
	if role == "admin" {
		return domain.Allowance{Unlimited: true, Selected: requested}, tx.Commit()
	}
	location, _ := time.LoadLocation("Asia/Shanghai")
	localDate := at.In(location).Format("2006-01-02")
	var used int
	err = tx.QueryRow(`SELECT COALESCE(SUM(selected_count),0) FROM daily_target_usage
	  WHERE douyin_uid=? AND local_date=?`, douyinUID, localDate).Scan(&used)
	if err != nil {
		return domain.Allowance{}, err
	}
	remaining := domain.DailyTargetLimit - used
	if remaining < 0 {
		remaining = 0
	}
	selected := requested
	if selected > remaining {
		selected = remaining
	}
	if selected > 0 {
		_, err = tx.Exec(`INSERT INTO daily_target_usage(owner_user_id,douyin_uid,local_date,selected_count,updated_at)
          VALUES(?,?,?,?,?) ON CONFLICT(owner_user_id,douyin_uid,local_date)
          DO UPDATE SET selected_count=selected_count+excluded.selected_count,updated_at=excluded.updated_at`,
			ownerID, douyinUID, localDate, selected, at.UTC().UnixMilli())
		if err != nil {
			return domain.Allowance{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return domain.Allowance{}, err
	}
	return domain.Allowance{Limit: domain.DailyTargetLimit, UsedBefore: used, Selected: selected, UsedAfter: used + selected}, nil
}
