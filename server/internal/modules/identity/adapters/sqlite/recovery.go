package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
	"time"
)

func (r Repository) CreateAdminRecoveryToken(token string, now, expires time.Time) (domain.User, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.User{}, err
	}
	defer tx.Rollback()
	var user domain.User
	err = tx.QueryRow(`SELECT id,account,role,status,account_lifecycle_no FROM platform_users
	  WHERE role='admin' AND status='active' AND cancelled_at IS NULL`).
		Scan(&user.ID, &user.Account, &user.Role, &user.Status, &user.LifecycleNo)
	if err != nil {
		return domain.User{}, application.ErrRecoveryUnavailable
	}
	if _, err = tx.Exec("DELETE FROM admin_recovery_tokens WHERE used_at IS NULL OR expires_at<=?", now.UTC().UnixMilli()); err != nil {
		return domain.User{}, err
	}
	if _, err = tx.Exec(`INSERT INTO admin_recovery_tokens(token_hash,admin_user_id,expires_at,created_at) VALUES(?,?,?,?)`,
		tokenHash(token), user.ID, expires.UTC().UnixMilli(), now.UTC().UnixMilli()); err != nil {
		return domain.User{}, err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at)
	  VALUES(?,'generate_admin_recovery_session',?,json_object('expires_at',?),?)`,
		user.ID, user.ID, expires.UTC().Format(time.RFC3339), now.UTC().UnixMilli()); err != nil {
		return domain.User{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (r Repository) ConsumeAdminRecoveryToken(recoveryToken, sessionToken string, now, sessionExpires time.Time) (domain.User, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.User{}, err
	}
	defer tx.Rollback()
	var user domain.User
	err = tx.QueryRow(`SELECT u.id,u.account,u.role,u.status,u.account_lifecycle_no FROM admin_recovery_tokens t
	  JOIN platform_users u ON u.id=t.admin_user_id
	  WHERE t.token_hash=? AND t.used_at IS NULL AND t.expires_at>? AND u.role='admin' AND u.status='active'
	    AND u.cancelled_at IS NULL`, tokenHash(recoveryToken), now.UTC().UnixMilli()).
		Scan(&user.ID, &user.Account, &user.Role, &user.Status, &user.LifecycleNo)
	if err != nil {
		return domain.User{}, application.ErrRecoveryInvalid
	}
	result, err := tx.Exec(`UPDATE admin_recovery_tokens SET used_at=? WHERE token_hash=? AND used_at IS NULL`,
		now.UTC().UnixMilli(), tokenHash(recoveryToken))
	if err != nil {
		return domain.User{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return domain.User{}, application.ErrRecoveryInvalid
	}
	if _, err = tx.Exec(`INSERT INTO platform_sessions(token_hash,user_id,expires_at) VALUES(?,?,?)`,
		tokenHash(sessionToken), user.ID, sessionExpires.UTC().UnixMilli()); err != nil {
		return domain.User{}, err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at)
	  VALUES(?,'consume_admin_recovery_session',?,json_object('session_expires_at',?),?)`,
		user.ID, user.ID, sessionExpires.UTC().Format(time.RFC3339), now.UTC().UnixMilli()); err != nil {
		return domain.User{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (r Repository) TransferAdministrator(account string, now time.Time) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var previousID string
	if err = tx.QueryRow("SELECT id FROM platform_users WHERE role='admin'").Scan(&previousID); err != nil {
		return application.ErrRecoveryUnavailable
	}
	var targetID, status string
	err = tx.QueryRow(`SELECT u.id,u.status FROM platform_users u
	  WHERE u.account=? AND EXISTS(SELECT 1 FROM platform_external_identities e WHERE e.user_id=u.id)`, account).
		Scan(&targetID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return application.ErrUserNotFound
	}
	if err != nil {
		return err
	}
	if status != "active" {
		return application.ErrInvalidAccountState
	}
	if targetID == previousID {
		return nil
	}
	if _, err = tx.Exec("UPDATE platform_users SET role='user' WHERE id=?", previousID); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE platform_users SET role='admin' WHERE id=?", targetID); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE identity_bootstrap SET admin_bootstrap_completed=1,admin_user_id=? WHERE id=1`, targetID); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM platform_sessions WHERE user_id IN (?,?)", previousID, targetID); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM admin_recovery_tokens"); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at)
	  VALUES(?,'transfer_administrator',?,json_object('account',?,'source','server_cli'),?)`,
		previousID, targetID, account, now.UTC().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}
