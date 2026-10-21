package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"strings"
	"time"
)

func (r Repository) CreateLoginAttempt(snapshot domain.Snapshot) error {
	result, err := r.DB.Exec(`INSERT INTO douyin_login_attempts(
	  id,owner_user_id,owner_lifecycle_no,status,message,created_at,updated_at,expires_at,expected_uid)
	  SELECT ?,u.id,u.account_lifecycle_no,?,?,?,?,?,? FROM platform_users u
	  WHERE u.id=? AND u.cancelled_at IS NULL`, snapshot.ID, snapshot.Status, snapshot.Message,
		snapshot.CreatedAt.UTC().UnixMilli(), snapshot.UpdatedAt.UTC().UnixMilli(), timeMillis(snapshot.ExpiresAt), snapshot.ExpectedUID, snapshot.OwnerID)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return errors.New("platform owner not found for login attempt")
	}
	return nil
}

func (r Repository) UpdateLoginAttempt(snapshot domain.Snapshot) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var recorded bool
	if snapshot.Status == domain.LoggedIn {
		if err = tx.QueryRow(`SELECT maintenance_recorded FROM douyin_login_attempts WHERE id=? AND owner_user_id=?`, snapshot.ID, snapshot.OwnerID).Scan(&recorded); err != nil {
			return err
		}
	}
	var uid, douyinID, nickname any
	if snapshot.Identity != nil {
		uid, douyinID, nickname = snapshot.Identity.UID, snapshot.Identity.DouyinID, snapshot.Identity.Nickname
	}
	var code, phase, message, screenshot any
	if snapshot.Error != nil {
		code, phase, message = snapshot.Error.Code, snapshot.Error.Phase, snapshot.Error.Message
		screenshot = strings.TrimPrefix(snapshot.Error.ScreenshotURL, "/api/v1/error-screenshots/")
		if screenshot == "" || screenshot == snapshot.Error.ScreenshotURL {
			screenshot = nil
		}
	}
	var finished any
	if snapshot.Status.Terminal() {
		finished = snapshot.UpdatedAt.UTC().UnixMilli()
	}
	_, err = tx.Exec(`UPDATE douyin_login_attempts SET
	  status=?,message=?,douyin_uid=COALESCE(?,douyin_uid),douyin_id=COALESCE(?,douyin_id),
	  douyin_nickname=COALESCE(?,douyin_nickname),error_code=?,error_phase=?,error_message=?,
	  error_screenshot_id=?,updated_at=?,expires_at=COALESCE(?,expires_at),finished_at=COALESCE(?,finished_at),
	  result_type=CASE WHEN ?='logged_in' THEN COALESCE(
	    (SELECT event_type FROM douyin_account_ownership_history WHERE login_session_id=? ORDER BY id DESC LIMIT 1),
	    'credential_updated') ELSE result_type END
	  WHERE id=?`, snapshot.Status, snapshot.Message, uid, douyinID, nickname, code, phase, message, screenshot,
		snapshot.UpdatedAt.UTC().UnixMilli(), timeMillis(snapshot.ExpiresAt), finished, snapshot.Status, snapshot.ID, snapshot.ID)
	if err != nil {
		return err
	}
	if snapshot.Status == domain.LoggedIn && !recorded {
		if err = recordSuccessfulLogin(tx, snapshot); err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE douyin_login_attempts SET maintenance_recorded=1 WHERE id=?`, snapshot.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r Repository) RecoverLoginAttempts(now time.Time) error {
	_, err := r.DB.Exec(`UPDATE douyin_login_attempts SET
	  status='failed',message='服务已重启，原登录环境已释放，请重新添加抖音号',
	  error_code='login_environment_interrupted',error_phase='environment',
	  error_message='服务重启前登录尚未结束，临时登录环境已经释放',updated_at=?,finished_at=?
	  WHERE status NOT IN ('logged_in','failed','cancelled','expired')`, now.UTC().UnixMilli(), now.UTC().UnixMilli())
	return err
}

func (r Repository) ListLoginAttempts(adminID string, filter domain.LoginAttemptFilter) (domain.LoginAttemptPage, error) {
	var allowed bool
	if err := r.DB.QueryRow("SELECT role='admin' AND status='active' FROM platform_users WHERE id=?", adminID).Scan(&allowed); err != nil || !allowed {
		return domain.LoginAttemptPage{}, errAdminRequired
	}
	conditions := []string{"1=1"}
	arguments := []any{}
	if filter.OwnerAccount != "" {
		conditions = append(conditions, "u.account=?")
		arguments = append(arguments, filter.OwnerAccount)
	}
	if filter.Status != "" {
		conditions = append(conditions, "a.status=?")
		arguments = append(arguments, filter.Status)
	}
	if filter.CreatedFrom != nil {
		conditions = append(conditions, "a.created_at>=?")
		arguments = append(arguments, filter.CreatedFrom.UTC().UnixMilli())
	}
	if filter.CreatedTo != nil {
		conditions = append(conditions, "a.created_at<?")
		arguments = append(arguments, filter.CreatedTo.UTC().UnixMilli())
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	joins := " FROM douyin_login_attempts a JOIN platform_users u ON u.id=a.owner_user_id"
	var total int
	if err := r.DB.QueryRow("SELECT COUNT(*)"+joins+where, arguments...).Scan(&total); err != nil {
		return domain.LoginAttemptPage{}, err
	}
	queryArguments := append(append([]any{}, arguments...), filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT a.id,u.account,a.owner_lifecycle_no,a.status,a.message,
	  a.douyin_uid,a.douyin_id,a.douyin_nickname,a.result_type,a.error_code,a.error_phase,a.error_message,
	  CASE WHEN a.error_screenshot_id IS NULL THEN '' ELSE '/api/v1/error-screenshots/'||a.error_screenshot_id END,
	  a.created_at,a.updated_at,a.expires_at,a.finished_at`+joins+where+`
	  ORDER BY a.created_at DESC,a.id DESC LIMIT ? OFFSET ?`, queryArguments...)
	if err != nil {
		return domain.LoginAttemptPage{}, err
	}
	defer rows.Close()
	page := domain.LoginAttemptPage{Attempts: []domain.LoginAttemptRecord{}, Total: total}
	for rows.Next() {
		var item domain.LoginAttemptRecord
		var uid, douyinID, nickname, resultType sql.NullString
		var errorCode, errorPhase, errorMessage, screenshot sql.NullString
		var created, updated int64
		var expires, finished sql.NullInt64
		if err = rows.Scan(&item.ID, &item.OwnerPlatformAccount, &item.OwnerLifecycleNo, &item.Status, &item.Message,
			&uid, &douyinID, &nickname, &resultType, &errorCode, &errorPhase, &errorMessage, &screenshot,
			&created, &updated, &expires, &finished); err != nil {
			return domain.LoginAttemptPage{}, err
		}
		if uid.Valid || douyinID.Valid || nickname.Valid {
			item.Identity = &domain.Identity{UID: uid.String, DouyinID: douyinID.String, Nickname: nickname.String}
		}
		item.ResultType = resultType.String
		if errorCode.Valid || errorMessage.Valid {
			item.Error = &domain.ErrorRecord{Code: errorCode.String, Phase: errorPhase.String, Message: errorMessage.String, ScreenshotURL: screenshot.String}
		}
		item.CreatedAt, item.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
		if item.Error != nil {
			item.Error.OccurredAt = item.UpdatedAt
		}
		item.ExpiresAt, item.FinishedAt = nullableTime(expires), nullableTime(finished)
		page.Attempts = append(page.Attempts, item)
	}
	return page, rows.Err()
}

func timeMillis(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC().UnixMilli()
}
