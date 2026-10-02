package sqlite

import (
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"time"
)

func (r Repository) Remove(ownerID, uid string) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC().UnixMilli()
	result, err := tx.Exec(`UPDATE douyin_accounts SET active=0,automatic_sending_enabled=0,storage_state=x'',
	  credential_status='unchecked',credential_checked_at=NULL,credential_last_valid_at=NULL,
	  credential_message='',credential_screenshot_id=NULL,updated_at=?
	  WHERE uid=? AND owner_user_id=? AND active=1`, now, uid, ownerID)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return application.ErrAccountNotFound
	}
	if _, err = tx.Exec(`UPDATE douyin_bindings SET ended_at=?,end_reason='user_unbound'
	  WHERE douyin_uid=? AND owner_user_id=? AND ended_at IS NULL`, now, uid, ownerID); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM automation_settings WHERE douyin_uid=?", uid); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE execution_queue SET status='cancelled',finished_at=?,heartbeat_at=?,
	  failure_message='抖音号已解绑，尚未开始的任务已取消'
	  WHERE douyin_uid=? AND owner_user_id=? AND status='queued'`, now, now, uid, ownerID); err != nil {
		return err
	}
	return tx.Commit()
}
