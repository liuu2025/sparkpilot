package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"strings"
	"time"
)

var errAdminRequired = errors.New("administrator role required")

func (r Repository) ListAll(adminID string, filter domain.AccountFilter) (domain.AccountPage, error) {
	var admin bool
	if err := r.DB.QueryRow("SELECT role='admin' AND status='active' FROM platform_users WHERE id=?", adminID).Scan(&admin); err != nil || !admin {
		return domain.AccountPage{}, errAdminRequired
	}
	conditions := []string{"a.active=1"}
	arguments := []any{}
	if filter.OwnerAccount != "" {
		conditions = append(conditions, "u.account=?")
		arguments = append(arguments, filter.OwnerAccount)
	}
	if filter.CredentialStatus != "" {
		conditions = append(conditions, "a.credential_status=?")
		arguments = append(arguments, filter.CredentialStatus)
	}
	if filter.Automatic != nil {
		conditions = append(conditions, "a.automatic_sending_enabled=?")
		arguments = append(arguments, *filter.Automatic)
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	var total int
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM douyin_accounts a JOIN platform_users u ON u.id=a.owner_user_id`+where, arguments...).Scan(&total); err != nil {
		return domain.AccountPage{}, err
	}
	queryArguments := append(append([]any{}, arguments...), filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT a.uid,a.douyin_id,a.nickname,u.account,a.automatic_sending_enabled,
	  a.credential_status,a.credential_checked_at,a.credential_last_valid_at,a.credential_message,
	  CASE WHEN a.credential_screenshot_id IS NULL THEN '' ELSE '/api/v1/error-screenshots/'||a.credential_screenshot_id END,
	  a.management_order,a.created_at
	  FROM douyin_accounts a JOIN platform_users u ON u.id=a.owner_user_id`+where+`
	  ORDER BY u.created_seq,a.management_order LIMIT ? OFFSET ?`, queryArguments...)
	if err != nil {
		return domain.AccountPage{}, err
	}
	defer rows.Close()
	page := domain.AccountPage{Accounts: []domain.AdminAccount{}, Total: total}
	for rows.Next() {
		var item domain.AdminAccount
		var checked, valid sql.NullInt64
		var created int64
		if err = rows.Scan(&item.Identity.UID, &item.Identity.DouyinID, &item.Identity.Nickname, &item.OwnerPlatformAccount,
			&item.AutomaticSendingEnabled, &item.Credential.Status, &checked, &valid, &item.Credential.Message,
			&item.Credential.ScreenshotURL, &item.ManagementOrder, &created); err != nil {
			return domain.AccountPage{}, err
		}
		item.Credential.CheckedAt = nullableTime(checked)
		item.Credential.LastValidAt = nullableTime(valid)
		item.CreatedAt = time.UnixMilli(created).UTC()
		page.Accounts = append(page.Accounts, item)
	}
	return page, rows.Err()
}
