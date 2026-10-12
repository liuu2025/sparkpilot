package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"strings"
	"time"
)

func (r Repository) ListUsers(adminID string, filter domain.UserFilter) (domain.UserPage, error) {
	if err := requireAdmin(r.DB, adminID); err != nil {
		return domain.UserPage{}, err
	}
	conditions := []string{"1=1"}
	arguments := []any{}
	if filter.Query != "" {
		conditions = append(conditions, "u.account LIKE ?")
		arguments = append(arguments, "%"+filter.Query+"%")
	}
	if filter.Role != "" {
		conditions = append(conditions, "u.role=?")
		arguments = append(arguments, filter.Role)
	}
	if filter.Status != "" {
		if filter.Status == "cancelled" {
			conditions = append(conditions, "u.cancelled_at IS NOT NULL")
		} else {
			conditions = append(conditions, "u.status=? AND u.cancelled_at IS NULL")
			arguments = append(arguments, filter.Status)
		}
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	var total int
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM platform_users u"+where, arguments...).Scan(&total); err != nil {
		return domain.UserPage{}, err
	}
	queryArguments := append(append([]any{}, arguments...), filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT u.id,u.account,u.role,CASE WHEN u.cancelled_at IS NOT NULL THEN 'cancelled' ELSE u.status END,
	  u.created_at,u.disabled_at,u.disabled_reason,u.cancelled_at,u.account_lifecycle_no,
	  (SELECT COUNT(*) FROM douyin_accounts a WHERE a.owner_user_id=u.id AND a.active=1),
	  COALESCE((SELECT w.balance FROM permanent_quota_wallets w
	    WHERE w.owner_user_id=u.id AND w.owner_lifecycle_no=u.account_lifecycle_no),0)
	  FROM platform_users u`+where+` ORDER BY u.created_seq LIMIT ? OFFSET ?`, queryArguments...)
	if err != nil {
		return domain.UserPage{}, err
	}
	defer rows.Close()
	result := domain.UserPage{Users: []domain.AdminUser{}, Total: total}
	userIDs := make([]string, 0, filter.Limit)
	for rows.Next() {
		var item domain.AdminUser
		var userID string
		var created int64
		var disabled sql.NullInt64
		var cancelled sql.NullInt64
		if err = rows.Scan(&userID, &item.Account, &item.Role, &item.Status, &created, &disabled, &item.DisabledReason,
			&cancelled, &item.LifecycleNo, &item.DouyinAccountCount, &item.PermanentQuota); err != nil {
			return domain.UserPage{}, err
		}
		item.CreatedAt = time.UnixMilli(created).UTC()
		if disabled.Valid {
			value := time.UnixMilli(disabled.Int64).UTC()
			item.DisabledAt = &value
		}
		if cancelled.Valid {
			value := time.UnixMilli(cancelled.Int64).UTC()
			item.CancelledAt = &value
		}
		result.Users = append(result.Users, item)
		userIDs = append(userIDs, userID)
	}
	if err = rows.Err(); err != nil {
		return domain.UserPage{}, err
	}
	if err = rows.Close(); err != nil {
		return domain.UserPage{}, err
	}
	subscriptions := subscriptionsqlite.Repository{DB: r.DB}
	now := time.Now().UTC()
	for index, userID := range userIDs {
		result.Users[index].Subscription, err = subscriptions.Summary(userID, now)
		if err != nil {
			return domain.UserPage{}, err
		}
	}
	return result, nil
}

func (r Repository) SetUserStatus(adminID, account, status, reason string, now time.Time) error {
	if status != "active" && status != "disabled" {
		return application.ErrInvalidAccountState
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return err
	}
	var targetID, role, previous string
	var cancelled sql.NullInt64
	if err = tx.QueryRow("SELECT id,role,status,cancelled_at FROM platform_users WHERE account=?", account).
		Scan(&targetID, &role, &previous, &cancelled); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return application.ErrUserNotFound
		}
		return err
	}
	if role == "admin" {
		return application.ErrAdminStatusChange
	}
	if cancelled.Valid {
		return application.ErrAccountCancelled
	}
	var disabledAt, disabledBy any
	storedReason := ""
	if status == "disabled" {
		disabledAt, disabledBy, storedReason = now.UTC().UnixMilli(), adminID, strings.TrimSpace(reason)
	}
	if _, err = tx.Exec(`UPDATE platform_users SET status=?,disabled_at=?,disabled_by=?,disabled_reason=? WHERE id=?`,
		status, disabledAt, disabledBy, storedReason, targetID); err != nil {
		return err
	}
	if status == "disabled" {
		if _, err = tx.Exec("DELETE FROM platform_sessions WHERE user_id=?", targetID); err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE douyin_accounts SET automatic_sending_enabled=0,updated_at=? WHERE owner_user_id=? AND active=1", now.UTC().UnixMilli(), targetID); err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE execution_queue SET status='cancelled',finished_at=?,failure_message='平台账号已被管理员禁用，排队任务已取消'
		  WHERE owner_user_id=? AND status='queued'`, now.UTC().UnixMilli(), targetID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at)
	  VALUES(?,'set_platform_user_status',?,json_object('account',?,'previous_status',?,'status',?,'reason',?),?)`,
		adminID, targetID, account, previous, status, storedReason, now.UTC().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

type queryRower interface {
	QueryRow(string, ...any) *sql.Row
}

func requireAdmin(db queryRower, id string) error {
	var role, status string
	var cancelled sql.NullInt64
	if err := db.QueryRow("SELECT role,status,cancelled_at FROM platform_users WHERE id=?", id).Scan(&role, &status, &cancelled); err != nil || role != "admin" || status != "active" || cancelled.Valid {
		return application.ErrAdminRequired
	}
	return nil
}
