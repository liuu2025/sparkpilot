package sqlite

import (
	"database/sql"
	"encoding/json"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"strings"
	"time"
)

type rowQuerier interface{ QueryRow(string, ...any) *sql.Row }

func managementOwner(q rowQuerier, adminID, uid string) (string, error) {
	var owner string
	err := q.QueryRow(`SELECT a.owner_user_id FROM douyin_accounts a
 JOIN platform_users owner ON owner.id=a.owner_user_id AND owner.cancelled_at IS NULL
 JOIN platform_users admin ON admin.id=? AND admin.role='admin' AND admin.status='active' AND admin.cancelled_at IS NULL
 WHERE a.uid=? AND a.active=1`, adminID, uid).Scan(&owner)
	if err != nil {
		return "", application.ErrAccountNotFound
	}
	return owner, nil
}

func (r Repository) AdminOwner(adminID, uid string) (string, error) {
	return managementOwner(r.DB, adminID, uid)
}

func (r Repository) AuditAdminAction(adminID, ownerID, uid, action string) error {
	_, err := r.DB.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,douyin_uid,details_json,created_at)
	  VALUES(?,?,?,?,json('{}'),?)`, adminID, action, ownerID, uid, time.Now().UTC().UnixMilli())
	return err
}

func (r Repository) AdminAccount(adminID, uid string) (domain.AdminAccount, error) {
	owner, err := managementOwner(r.DB, adminID, uid)
	if err != nil {
		return domain.AdminAccount{}, err
	}
	accounts, err := r.List(owner)
	if err != nil {
		return domain.AdminAccount{}, err
	}
	for _, a := range accounts {
		if a.Identity.UID == uid {
			var number, ownerStatus string
			var order int
			var createdAt int64
			if err = r.DB.QueryRow(`SELECT u.account,u.status,a.management_order,a.created_at FROM douyin_accounts a JOIN platform_users u ON u.id=a.owner_user_id WHERE a.uid=? AND a.owner_user_id=? AND a.active=1`, uid, owner).Scan(&number, &ownerStatus, &order, &createdAt); err != nil {
				return domain.AdminAccount{}, err
			}
			item := domain.AdminAccount{OwnerID: owner, OwnerStatus: ownerStatus, Identity: a.Identity, OwnerPlatformAccount: number,
				ManagementOrder: order, CreatedAt: time.UnixMilli(createdAt).UTC(), AutomaticSendingEnabled: a.AutomaticSendingEnabled, Credential: a.Credential, LoginMaintenance: a.LoginMaintenance}
			var realSending bool
			if err = r.DB.QueryRow("SELECT bool_value FROM system_settings WHERE key='real_sending_enabled'").Scan(&realSending); err != nil {
				return domain.AdminAccount{}, err
			}
			if err = r.enrichAdminAccount(&item, realSending, time.Now().UTC(), nil); err != nil {
				return domain.AdminAccount{}, err
			}
			return item, nil
		}
	}
	return domain.AdminAccount{}, application.ErrAccountNotFound
}
func (r Repository) AdminSettings(adminID, uid string) (domain.AutomationSettings, error) {
	owner, err := managementOwner(r.DB, adminID, uid)
	if err != nil {
		return domain.AutomationSettings{}, err
	}
	return r.GetAutomationSettings(owner, uid)
}

func (r Repository) AdminSaveSettings(adminID string, settings domain.AutomationSettings) (domain.AutomationSettings, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.AutomationSettings{}, err
	}
	defer tx.Rollback()
	owner, err := managementOwner(tx, adminID, settings.DouyinUID)
	if err != nil {
		return domain.AutomationSettings{}, err
	}
	var first, second any
	if len(settings.ScheduleTimes) > 0 {
		first = parseMinute(settings.ScheduleTimes[0])
	}
	if len(settings.ScheduleTimes) > 1 {
		second = parseMinute(settings.ScheduleTimes[1])
	}
	contentType := settings.DefaultContentType
	if contentType == "" {
		contentType = "text"
	}
	result, err := tx.Exec(`UPDATE automation_settings SET message_text=?,include_real_time=?,message_time_format=?,default_content_type=?,default_emoji_name=?,schedule_first_minute=?,schedule_second_minute=?,timezone=?,updated_at=? WHERE douyin_uid=?`,
		settings.MessageText, settings.IncludeRealTime, settings.MessageTimeFormat, contentType, settings.DefaultEmojiName, first, second, settings.Timezone, settings.UpdatedAt.UnixMilli(), settings.DouyinUID)
	if err != nil {
		return domain.AutomationSettings{}, err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return domain.AutomationSettings{}, application.ErrAccountNotFound
	}
	// Record settings metadata, not message contents or credentials.
	details, _ := json.Marshal(map[string]any{"schedule_times": settings.ScheduleTimes, "message_time_format": settings.MessageTimeFormat, "message_length": len([]rune(settings.MessageText)), "default_content_type": contentType, "default_emoji_name": settings.DefaultEmojiName})
	if err = managementAudit(tx, adminID, owner, settings.DouyinUID, "admin_update_settings", details); err != nil {
		return domain.AutomationSettings{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.AutomationSettings{}, err
	}
	return settings, nil
}
func (r Repository) AdminAutomatic(adminID, uid string, enabled bool) (domain.Account, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.Account{}, err
	}
	defer tx.Rollback()
	owner, err := managementOwner(tx, adminID, uid)
	if err != nil {
		return domain.Account{}, err
	}
	if enabled {
		var message, contentType, emojiName, userStatus string
		var first sql.NullInt64
		err = tx.QueryRow(`SELECT s.message_text,s.default_content_type,s.default_emoji_name,s.schedule_first_minute,u.status FROM automation_settings s JOIN platform_users u ON u.id=? WHERE s.douyin_uid=?`, owner, uid).Scan(&message, &contentType, &emojiName, &first, &userStatus)
		if err != nil {
			return domain.Account{}, err
		}
		if contentType == "emoji" {
			if strings.TrimSpace(emojiName) == "" {
				return domain.Account{}, application.ErrEmojiRequired
			}
		} else if strings.TrimSpace(message) == "" {
			return domain.Account{}, application.ErrMessageRequired
		}
		if !first.Valid || userStatus != "active" {
			return domain.Account{}, application.ErrSettingsIncomplete
		}
	}
	if _, err = tx.Exec(`UPDATE douyin_accounts SET automatic_sending_enabled=?,updated_at=? WHERE uid=?`, enabled, time.Now().UnixMilli(), uid); err != nil {
		return domain.Account{}, err
	}
	details, _ := json.Marshal(map[string]bool{"enabled": enabled})
	if err = managementAudit(tx, adminID, owner, uid, "admin_set_automatic", details); err != nil {
		return domain.Account{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.Account{}, err
	}
	a, err := r.AdminAccount(adminID, uid)
	return domain.Account{Identity: a.Identity, AutomaticSendingEnabled: a.AutomaticSendingEnabled, Credential: a.Credential, LoginMaintenance: a.LoginMaintenance}, err
}
func managementAudit(tx *sql.Tx, admin, owner, uid, action string, details []byte) error {
	_, err := tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,douyin_uid,details_json,created_at) VALUES(?,?,?,?,?,?)`, admin, action, owner, uid, string(details), time.Now().UnixMilli())
	return err
}
