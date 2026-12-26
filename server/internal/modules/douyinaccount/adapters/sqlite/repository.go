package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"path/filepath"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"time"
)

type Repository struct {
	DB             *sql.DB
	SharedDir      string
	LegacyDir      string
	TransferEffect func(*sql.Tx, string, string, string, time.Time) error
}

func (r Repository) Save(ctx context.Context, identity domain.Identity, state []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	owner := domain.Owner(ctx)
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existingOwner string
	var order int
	var active bool
	err = tx.QueryRow("SELECT owner_user_id, management_order, active FROM douyin_accounts WHERE uid=?", identity.UID).Scan(&existingOwner, &order, &active)
	missing := errors.Is(err, sql.ErrNoRows)
	if err != nil && !missing {
		return err
	}
	newBinding := missing || existingOwner != owner || !active
	var ownerLifecycle int
	if newBinding {
		var role string
		var cancelled sql.NullInt64
		if roleErr := tx.QueryRow("SELECT role,account_lifecycle_no,cancelled_at FROM platform_users WHERE id=? AND status='active'", owner).
			Scan(&role, &ownerLifecycle, &cancelled); roleErr != nil || cancelled.Valid {
			if roleErr != nil {
				return roleErr
			}
			return application.ErrAccountNotFound
		}
		if ownerLifecycle < 1 {
			return application.ErrAccountNotFound
		}
		var count int
		if countErr := tx.QueryRow("SELECT COUNT(*) FROM douyin_accounts WHERE owner_user_id=? AND active=1", owner).Scan(&count); countErr != nil {
			return countErr
		}
		limit, limitErr := ownerAccountLimit(tx, owner, role, ownerLifecycle, time.Now().UTC().UnixMilli())
		if limitErr != nil {
			return limitErr
		}
		if count >= limit {
			return application.ErrAccountLimit
		}
	}
	if missing || existingOwner != owner {
		if err = tx.QueryRow("SELECT COALESCE(MAX(management_order),0)+1 FROM douyin_accounts WHERE owner_user_id=?", owner).Scan(&order); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	nowMillis := now.UnixMilli()
	if missing {
		_, err = tx.Exec(`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,
          automatic_sending_enabled,storage_state,credential_status,credential_checked_at,credential_last_valid_at,
          credential_message,created_at,updated_at,active)
	      VALUES(?,?,?,?,?,0,?,'valid',?,?,'登录凭证已通过恢复验证',?,?,1)`, identity.UID, owner,
			identity.DouyinID, identity.Nickname, order, state, nowMillis, nowMillis, nowMillis, nowMillis)
	} else {
		transferred := existingOwner != owner
		if transferred && r.TransferEffect != nil {
			if err = r.TransferEffect(tx, identity.UID, existingOwner, owner, now); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`UPDATE douyin_accounts SET owner_user_id=?,douyin_id=?,nickname=?,management_order=?,
          automatic_sending_enabled=CASE WHEN ? THEN 0 ELSE automatic_sending_enabled END,
          storage_state=?,credential_status='valid',credential_checked_at=?,credential_last_valid_at=?,
          credential_message='登录凭证已通过恢复验证',credential_screenshot_id=NULL,updated_at=?,active=1 WHERE uid=?`,
			owner, identity.DouyinID, identity.Nickname, order, transferred, state, nowMillis, nowMillis, nowMillis, identity.UID)
	}
	if err != nil {
		return err
	}
	if newBinding {
		if _, err = tx.Exec(`UPDATE douyin_bindings SET ended_at=?,end_reason=? WHERE douyin_uid=? AND ended_at IS NULL`,
			nowMillis, map[bool]string{true: "ownership_transferred", false: "rebound"}[existingOwner != owner], identity.UID); err != nil {
			return err
		}
		if _, err = tx.Exec(`INSERT INTO douyin_bindings(douyin_uid,owner_user_id,owner_lifecycle_no,started_at)
		  SELECT ?,?,?,? WHERE NOT EXISTS(
		    SELECT 1 FROM douyin_bindings WHERE douyin_uid=? AND ended_at IS NULL
		  )`, identity.UID, owner, ownerLifecycle, nowMillis, identity.UID); err != nil {
			return err
		}
		eventType := "rebind"
		var previousOwner any = existingOwner
		if missing {
			eventType = "initial_bind"
			previousOwner = nil
		} else if existingOwner != owner {
			eventType = "transfer"
		}
		var loginSession any = domain.LoginSession(ctx)
		if loginSession == "" {
			loginSession = nil
		}
		if _, err = tx.Exec(`INSERT INTO douyin_account_ownership_history(
          douyin_uid,previous_owner_user_id,new_owner_user_id,event_type,login_session_id,created_at)
          VALUES(?,?,?,?,?,?)`, identity.UID, previousOwner, owner, eventType, loginSession, nowMillis); err != nil {
			return err
		}
		// An unbind followed by a rebind by the same platform account is a new
		// management period. Do not silently restore its old message/schedule.
		if !missing && existingOwner == owner && !active {
			if _, err = tx.Exec("DELETE FROM automation_settings WHERE douyin_uid=?", identity.UID); err != nil {
				return err
			}
		}
	}
	if _, err = tx.Exec("INSERT INTO automation_settings(douyin_uid) VALUES(?) ON CONFLICT(douyin_uid) DO NOTHING", identity.UID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(r.SharedDir, "storage-state.json"), state)
}

func (r Repository) StorageState(ownerID, douyinUID string) ([]byte, error) {
	var state []byte
	err := r.DB.QueryRow(`SELECT a.storage_state FROM douyin_accounts a JOIN platform_users u ON u.id=a.owner_user_id
	  WHERE a.uid=? AND a.owner_user_id=? AND a.active=1 AND u.status='active' AND u.cancelled_at IS NULL`,
		douyinUID, ownerID).Scan(&state)
	return state, err
}

func (r Repository) CredentialStatus(ownerID, douyinUID string) (string, error) {
	var status string
	err := r.DB.QueryRow(`SELECT a.credential_status FROM douyin_accounts a JOIN platform_users u ON u.id=a.owner_user_id
	  WHERE a.uid=? AND a.owner_user_id=? AND a.active=1 AND u.status='active' AND u.cancelled_at IS NULL`,
		douyinUID, ownerID).Scan(&status)
	return status, err
}

func (r Repository) AccountActive(ownerID, douyinUID string) (bool, error) {
	var active bool
	err := r.DB.QueryRow(`SELECT a.active FROM douyin_accounts a JOIN platform_users u ON u.id=a.owner_user_id
	  WHERE a.uid=? AND a.owner_user_id=? AND u.cancelled_at IS NULL`, douyinUID, ownerID).Scan(&active)
	return active, err
}

func (r Repository) MarkCredentialChecking(ownerID, douyinUID string, checkedAt time.Time) error {
	result, err := r.DB.Exec(`UPDATE douyin_accounts SET credential_status='checking',credential_checked_at=?,
	  credential_message='正在检测登录凭证',credential_screenshot_id=NULL WHERE uid=? AND owner_user_id=? AND active=1`,
		checkedAt.UnixMilli(), douyinUID, ownerID)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return application.ErrAccountNotFound
	}
	return nil
}

func (r Repository) SaveCredentialResult(ownerID, douyinUID string, result automationdomain.CredentialResult) error {
	var screenshotID any
	if result.ScreenshotURL != "" {
		screenshotID = filepath.Base(result.ScreenshotURL)
	}
	var lastValidAt any
	if result.LastValidAt != nil {
		lastValidAt = result.LastValidAt.UnixMilli()
	}
	changed, err := r.DB.Exec(`UPDATE douyin_accounts SET credential_status=?,credential_checked_at=?,credential_message=?,
      credential_screenshot_id=?,credential_last_valid_at=COALESCE(?,credential_last_valid_at)
		WHERE uid=? AND owner_user_id=? AND active=1`, result.Status, result.CheckedAt.UnixMilli(), result.Message, screenshotID,
		lastValidAt, douyinUID, ownerID)
	if err != nil {
		return err
	}
	if count, _ := changed.RowsAffected(); count != 1 {
		return application.ErrAccountNotFound
	}
	return nil
}

func (r Repository) List(ownerID string) ([]domain.Account, error) {
	rows, err := r.DB.Query(`SELECT uid,douyin_id,nickname,automatic_sending_enabled,
      credential_status,credential_checked_at,credential_last_valid_at,credential_message,credential_screenshot_id
      FROM douyin_accounts
		WHERE owner_user_id=? AND active=1 ORDER BY management_order`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := make([]domain.Account, 0)
	for rows.Next() {
		var account domain.Account
		var checkedAt, lastValidAt sql.NullInt64
		var screenshotID sql.NullString
		if err = rows.Scan(&account.Identity.UID, &account.Identity.DouyinID, &account.Identity.Nickname, &account.AutomaticSendingEnabled,
			&account.Credential.Status, &checkedAt, &lastValidAt, &account.Credential.Message, &screenshotID); err != nil {
			return nil, err
		}
		account.Credential.CheckedAt = nullableTime(checkedAt)
		account.Credential.LastValidAt = nullableTime(lastValidAt)
		if screenshotID.Valid {
			account.Credential.ScreenshotURL = "/api/v1/error-screenshots/" + screenshotID.String
		}
		accounts = append(accounts, account)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range accounts {
		maintenance, maintenanceErr := r.LoginMaintenance(ownerID, accounts[i].Identity.UID, time.Now())
		if maintenanceErr != nil {
			log.Printf("读取抖音维护建议失败: %v", maintenanceErr)
			continue
		}
		accounts[i].LoginMaintenance = maintenance
	}
	return accounts, nil
}

func ownerAccountLimit(q interface{ QueryRow(string, ...any) *sql.Row }, ownerID, role string, lifecycle int, nowMS int64) (int, error) {
	if role == "admin" {
		return 2, nil
	}
	var limit int
	err := q.QueryRow(`SELECT COALESCE(MAX(CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.max_douyin_accounts ELSE ptc.max_douyin_accounts END),1)
	  FROM plan_tier_configs ptc
	  LEFT JOIN plan_tier_scheduled_changes s ON s.tier_code=ptc.tier_code
	  WHERE ptc.tier_code='free'
	     OR ptc.tier_code IN (
	       SELECT DISTINCT tier_code FROM package_entitlements
	       WHERE owner_user_id=? AND starts_at<=? AND expires_at>? AND terminated_at IS NULL
	       UNION
	       SELECT DISTINCT tier_code FROM long_term_authorizations
	       WHERE owner_user_id=? AND owner_lifecycle_no=? AND revoked_at IS NULL
	     )`, nowMS, ownerID, nowMS, nowMS, ownerID, lifecycle).Scan(&limit)
	if errors.Is(err, sql.ErrNoRows) {
		return 1, nil
	}
	return limit, err
}

func (r Repository) Capacity(ownerID string) (*int, error) {
	var role string
	var lifecycle int
	if err := r.DB.QueryRow("SELECT role,account_lifecycle_no FROM platform_users WHERE id=?", ownerID).Scan(&role, &lifecycle); err != nil {
		return nil, err
	}
	value, err := ownerAccountLimit(r.DB, ownerID, role, lifecycle, time.Now().UTC().UnixMilli())
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func (r Repository) SetAutomaticSending(ownerID, uid string, enabled bool) (domain.Account, error) {
	result, err := r.DB.Exec(`UPDATE douyin_accounts SET automatic_sending_enabled=?, updated_at=?
	  WHERE uid=? AND owner_user_id=? AND active=1`, enabled, time.Now().UTC().UnixMilli(), uid, ownerID)
	if err != nil {
		return domain.Account{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return domain.Account{}, application.ErrAccountNotFound
	}
	accounts, err := r.List(ownerID)
	if err != nil {
		return domain.Account{}, err
	}
	for _, account := range accounts {
		if account.Identity.UID == uid {
			return account, nil
		}
	}
	return domain.Account{}, application.ErrAccountNotFound
}

func nullableTime(value sql.NullInt64) *time.Time {
	if !value.Valid {
		return nil
	}
	parsed := time.UnixMilli(value.Int64).UTC()
	return &parsed
}
