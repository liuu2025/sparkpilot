package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"strings"
	"time"
)

func (r Repository) ListBindings(adminID string, filter domain.BindingFilter) (domain.BindingPage, error) {
	var allowed bool
	if err := r.DB.QueryRow(`SELECT role='admin' AND status='active' AND cancelled_at IS NULL
	  FROM platform_users WHERE id=?`, adminID).Scan(&allowed); err != nil || !allowed {
		return domain.BindingPage{}, errors.New("administrator role required")
	}
	conditions := []string{"1=1"}
	arguments := []any{}
	if filter.OwnerAccount != "" {
		conditions = append(conditions, "u.account=?")
		arguments = append(arguments, filter.OwnerAccount)
	}
	if filter.DouyinUID != "" {
		conditions = append(conditions, "b.douyin_uid=?")
		arguments = append(arguments, filter.DouyinUID)
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	joins := ` FROM douyin_bindings b JOIN douyin_accounts a ON a.uid=b.douyin_uid
	  JOIN platform_users u ON u.id=b.owner_user_id`
	var total int
	if err := r.DB.QueryRow("SELECT COUNT(*)"+joins+where, arguments...).Scan(&total); err != nil {
		return domain.BindingPage{}, err
	}
	arguments = append(arguments, filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT b.id,b.douyin_uid,a.douyin_id,a.nickname,u.account,b.owner_lifecycle_no,
	  b.started_at,b.ended_at,b.end_reason,b.ended_at IS NULL`+joins+where+`
	  ORDER BY b.started_at DESC,b.id DESC LIMIT ? OFFSET ?`, arguments...)
	if err != nil {
		return domain.BindingPage{}, err
	}
	defer rows.Close()
	page := domain.BindingPage{Bindings: []domain.BindingRecord{}, Total: total}
	for rows.Next() {
		var item domain.BindingRecord
		var started int64
		var ended sql.NullInt64
		if err = rows.Scan(&item.ID, &item.Identity.UID, &item.Identity.DouyinID, &item.Identity.Nickname,
			&item.OwnerPlatformAccount, &item.OwnerLifecycleNo, &started, &ended, &item.EndReason, &item.Current); err != nil {
			return domain.BindingPage{}, err
		}
		item.StartedAt = time.UnixMilli(started).UTC()
		if ended.Valid {
			value := time.UnixMilli(ended.Int64).UTC()
			item.EndedAt = &value
		}
		page.Bindings = append(page.Bindings, item)
	}
	return page, rows.Err()
}
