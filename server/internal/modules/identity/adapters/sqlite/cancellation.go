package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/identity/application"
	"time"
)

// CancelVerified performs the complete account cancellation transition in one
// transaction. Historical records remain, while all live authority and
// credentials are removed.
func (r Repository) CancelVerified(userID, provider, subject string, now time.Time) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = cancelVerifiedTx(tx, userID, provider, subject, now); err != nil {
		return err
	}
	return tx.Commit()
}
func cancelVerifiedTx(tx *sql.Tx, userID, provider, subject string, now time.Time) error {
	var role string
	var lifecycle int
	var cancelled sql.NullInt64
	err := tx.QueryRow(`SELECT u.role,u.account_lifecycle_no,u.cancelled_at
	  FROM platform_users u JOIN platform_external_identities e ON e.user_id=u.id
	  WHERE u.id=? AND e.provider=? AND e.subject=?`, userID, provider, subject).
		Scan(&role, &lifecycle, &cancelled)
	if errors.Is(err, sql.ErrNoRows) {
		return application.ErrIdentityMismatch
	}
	if err != nil {
		return err
	}
	if role == "admin" {
		return application.ErrAdminCancellation
	}
	if cancelled.Valid {
		return application.ErrAccountCancelled
	}
	millis := now.UTC().UnixMilli()
	if _, err = tx.Exec(`UPDATE platform_account_lifecycles SET ended_at=?,end_reason='user_cancelled'
	  WHERE user_id=? AND lifecycle_no=? AND ended_at IS NULL`, millis, userID, lifecycle); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE douyin_bindings SET ended_at=?,end_reason='platform_account_cancelled'
	  WHERE owner_user_id=? AND owner_lifecycle_no=? AND ended_at IS NULL`, millis, userID, lifecycle); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM automation_settings WHERE douyin_uid IN
	  (SELECT uid FROM douyin_accounts WHERE owner_user_id=? AND active=1)`, userID); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE douyin_accounts SET active=0,automatic_sending_enabled=0,storage_state=x'',
	  credential_status='unchecked',credential_checked_at=NULL,credential_last_valid_at=NULL,
	  credential_message='',credential_screenshot_id=NULL,updated_at=?
	  WHERE owner_user_id=? AND active=1`, millis, userID); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE execution_queue SET status='cancelled',finished_at=?,heartbeat_at=?,
	  failure_message='平台账号已注销，尚未开始的任务已取消'
	  WHERE owner_user_id=? AND status='queued'`, millis, millis, userID); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE package_entitlements SET terminated_at=?,termination_reason='platform_account_cancelled'
	  WHERE owner_user_id=? AND terminated_at IS NULL AND expires_at>?`, millis, userID, millis); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM platform_sessions WHERE user_id=?", userID); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE platform_users SET cancelled_at=? WHERE id=?", millis, userID); err != nil {
		return err
	}
	return nil
}
