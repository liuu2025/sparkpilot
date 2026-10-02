package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/adminops/domain"
	"strings"
	"time"
)

type Repository struct{ DB *sql.DB }

func (r Repository) List(adminID string, filter domain.AuditFilter) (domain.AuditPage, error) {
	var allowed bool
	if err := r.DB.QueryRow("SELECT role='admin' AND status='active' FROM platform_users WHERE id=?", adminID).Scan(&allowed); err != nil || !allowed {
		return domain.AuditPage{}, errors.New("administrator role required")
	}
	conditions := []string{"1=1"}
	arguments := []any{}
	if filter.ActorAccount != "" {
		conditions = append(conditions, "actor.account=?")
		arguments = append(arguments, filter.ActorAccount)
	}
	if filter.TargetAccount != "" {
		conditions = append(conditions, "target.account=?")
		arguments = append(arguments, filter.TargetAccount)
	}
	if filter.Action != "" {
		conditions = append(conditions, "l.action=?")
		arguments = append(arguments, filter.Action)
	}
	if filter.CreatedFrom != nil {
		conditions = append(conditions, "l.created_at>=?")
		arguments = append(arguments, filter.CreatedFrom.UTC().UnixMilli())
	}
	if filter.CreatedTo != nil {
		conditions = append(conditions, "l.created_at<?")
		arguments = append(arguments, filter.CreatedTo.UTC().UnixMilli())
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	joins := ` FROM admin_audit_log l
	  JOIN platform_users actor ON actor.id=l.admin_user_id
	  LEFT JOIN platform_users target ON target.id=l.target_user_id
	  LEFT JOIN douyin_accounts a ON a.uid=l.douyin_uid`
	var total int
	if err := r.DB.QueryRow("SELECT COUNT(*)"+joins+where, arguments...).Scan(&total); err != nil {
		return domain.AuditPage{}, err
	}
	queryArguments := append(append([]any{}, arguments...), filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT l.id,actor.account,l.action,COALESCE(target.account,''),
	  COALESCE(l.douyin_uid,''),COALESCE(a.nickname,''),COALESCE(l.details_json,'{}'),l.created_at`+
		joins+where+` ORDER BY l.created_at DESC,l.id DESC LIMIT ? OFFSET ?`, queryArguments...)
	if err != nil {
		return domain.AuditPage{}, err
	}
	defer rows.Close()
	page := domain.AuditPage{Records: []domain.AuditRecord{}, Total: total}
	for rows.Next() {
		var item domain.AuditRecord
		var created int64
		var details string
		if err = rows.Scan(&item.ID, &item.ActorPlatformAccount, &item.Action, &item.TargetPlatformAccount,
			&item.DouyinUID, &item.DouyinNickname, &details, &created); err != nil {
			return domain.AuditPage{}, err
		}
		item.Details = []byte(details)
		item.CreatedAt = time.UnixMilli(created).UTC()
		page.Records = append(page.Records, item)
	}
	return page, rows.Err()
}
