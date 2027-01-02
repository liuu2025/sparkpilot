package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	schedulerdomain "sparkpilot/server/internal/modules/scheduler/domain"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	subscriptiondomain "sparkpilot/server/internal/modules/subscription/domain"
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
	orderArguments := []any{}
	order := " ORDER BY u.created_seq,a.management_order"
	if filter.Query != "" {
		pattern := "%" + escapeLike(filter.Query) + "%"
		conditions = append(conditions, `(u.account LIKE ? ESCAPE '\' OR a.douyin_id LIKE ? ESCAPE '\' OR a.nickname LIKE ? ESCAPE '\')`)
		arguments = append(arguments, pattern, pattern, pattern)
		order = ` ORDER BY CASE
          WHEN a.douyin_id=? THEN 0
          WHEN u.account=? THEN 1
          WHEN a.nickname=? THEN 2
          WHEN a.douyin_id LIKE ? ESCAPE '\' THEN 3
          WHEN u.account LIKE ? ESCAPE '\' THEN 4
          ELSE 5 END,u.created_seq,a.management_order`
		orderArguments = append(orderArguments, filter.Query, filter.Query, filter.Query, pattern, pattern)
	}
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
	queryArguments := append(append(append([]any{}, arguments...), orderArguments...), filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT a.owner_user_id,u.status,u.account_lifecycle_no,a.uid,a.douyin_id,a.nickname,u.account,a.automatic_sending_enabled,
	  a.credential_status,a.credential_checked_at,a.credential_last_valid_at,a.credential_message,
	  CASE WHEN a.credential_screenshot_id IS NULL THEN '' ELSE '/api/v1/error-screenshots/'||a.credential_screenshot_id END,
	  a.management_order,a.created_at
	  FROM douyin_accounts a JOIN platform_users u ON u.id=a.owner_user_id`+where+order+` LIMIT ? OFFSET ?`, queryArguments...)
	if err != nil {
		return domain.AccountPage{}, err
	}
	defer rows.Close()
	page := domain.AccountPage{Accounts: []domain.AdminAccount{}, Total: total}
	for rows.Next() {
		var item domain.AdminAccount
		var checked, valid sql.NullInt64
		var created int64
		if err = rows.Scan(&item.OwnerID, &item.OwnerStatus, &item.OwnerLifecycleNo, &item.Identity.UID, &item.Identity.DouyinID, &item.Identity.Nickname, &item.OwnerPlatformAccount,
			&item.AutomaticSendingEnabled, &item.Credential.Status, &checked, &valid, &item.Credential.Message,
			&item.Credential.ScreenshotURL, &item.ManagementOrder, &created); err != nil {
			return domain.AccountPage{}, err
		}
		item.Credential.CheckedAt = nullableTime(checked)
		item.Credential.LastValidAt = nullableTime(valid)
		item.CreatedAt = time.UnixMilli(created).UTC()
		page.Accounts = append(page.Accounts, item)
	}
	if err = rows.Err(); err != nil {
		return domain.AccountPage{}, err
	}
	if err = rows.Close(); err != nil {
		return domain.AccountPage{}, err
	}
	var realSending bool
	if err = r.DB.QueryRow("SELECT bool_value FROM system_settings WHERE key='real_sending_enabled'").Scan(&realSending); err != nil {
		return domain.AccountPage{}, err
	}
	now := time.Now().UTC()
	subCache := make(map[string]subscriptiondomain.Summary)
	for index := range page.Accounts {
		if err = r.enrichAdminAccount(&page.Accounts[index], realSending, now, subCache); err != nil {
			return domain.AccountPage{}, err
		}
	}
	return page, nil
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

func (r Repository) enrichAdminAccount(item *domain.AdminAccount, realSending bool, now time.Time, subCache map[string]subscriptiondomain.Summary) error {
	subscriptions := subscriptionsqlite.Repository{DB: r.DB}
	if cached, ok := subCache[item.OwnerID]; ok {
		item.Subscription = cached
	} else {
		summary, err := subscriptions.Summary(item.OwnerID, now)
		if err != nil {
			return err
		}
		if subCache != nil {
			subCache[item.OwnerID] = summary
		}
		item.Subscription = summary
	}
	var err error
	set := func(reason, message string) {
		item.Participation = domain.Participation{Reason: reason, Message: message}
	}
	if item.OwnerStatus != "active" {
		set("owner_disabled", "暂不参与发送：平台账号已禁用")
		return nil
	}
	switch item.Credential.Status {
	case "invalid":
		set("credential_invalid", "暂不参与发送：登录已失效")
		return nil
	case "mismatch":
		set("credential_mismatch", "暂不参与发送：登录账号不匹配")
		return nil
	case "checking":
		set("credential_checking", "暂不参与发送：正在检测登录状态")
		return nil
	}
	if !item.AutomaticSendingEnabled {
		set("automatic_disabled", "暂不参与发送：自动发送未开启")
		return nil
	}
	var message, contentType, emojiName, timezone string
	var first, second sql.NullInt64
	err = r.DB.QueryRow(`SELECT message_text,default_content_type,default_emoji_name,timezone,schedule_first_minute,schedule_second_minute
	  FROM automation_settings WHERE douyin_uid=?`, item.Identity.UID).Scan(&message, &contentType, &emojiName, &timezone, &first, &second)
	hasContent := strings.TrimSpace(message) != "" || (contentType == "emoji" && strings.TrimSpace(emojiName) != "")
	if errors.Is(err, sql.ErrNoRows) || !hasContent || !first.Valid {
		set("settings_incomplete", "暂不参与发送：请完善发送设置")
		return nil
	}
	if err != nil {
		return err
	}
	if !realSending {
		set("system_disabled", "暂不参与发送：系统发送暂不可用")
		return nil
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return err
	}
	local := now.In(location)
	dayStart := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	var scheduledUsed int
	if err = r.DB.QueryRow(`SELECT COUNT(*) FROM execution_queue
	  WHERE douyin_uid=? AND source='scheduled' AND status<>'cancelled' AND scheduled_for>=? AND scheduled_for<?`,
		item.Identity.UID, dayStart.UTC().UnixMilli(), dayStart.AddDate(0, 0, 1).UTC().UnixMilli()).Scan(&scheduledUsed); err != nil {
		return err
	}
	times := []string{minuteText(first.Int64)}
	if second.Valid {
		times = append(times, minuteText(second.Int64))
	}
	occurrences, err := schedulerdomain.NextEligibleOccurrences(now, timezone, times, 1, scheduledUsed, schedulerdomain.DailyScheduledRunLimit)
	if err != nil {
		return err
	}
	if len(occurrences) == 0 {
		set("settings_incomplete", "暂不参与发送：请完善发送设置")
		return nil
	}
	next := occurrences[0]
	item.Participation.NextOccurrence = &next
	active, err := subscriptions.HasActive(item.OwnerID, next)
	if err != nil {
		return err
	}
	if !active {
		if item.Subscription.State == "active" {
			set("subscription_expires_before_next", "暂不参与发送：下次计划时无有效套餐")
		} else if item.Subscription.State == "scheduled" {
			set("subscription_not_started", "暂不参与发送：套餐尚未生效")
		} else {
			set("subscription_missing", "暂不参与发送：暂无有效套餐")
		}
		item.Participation.NextOccurrence = &next
		return nil
	}
	item.Participation = domain.Participation{Eligible: true, Reason: "eligible", Message: "可参与定时发送", NextOccurrence: &next}
	return nil
}

func minuteText(value int64) string {
	return time.Date(2000, 1, 1, int(value)/60, int(value)%60, 0, 0, time.UTC).Format("15:04")
}
