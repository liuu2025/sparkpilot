package sqlite

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"sparkpilot/server/internal/modules/identity/domain"
	"time"
)

type Repository struct{ DB *sql.DB }

func (r Repository) Load() ([]domain.Credential, error) {
	rows, err := r.DB.Query(`SELECT id,account,role,
	  CASE WHEN cancelled_at IS NOT NULL THEN 'cancelled' ELSE status END,
	  account_lifecycle_no,password_salt,password_hash,auth_method FROM platform_users ORDER BY created_seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []domain.Credential
	for rows.Next() {
		var item domain.Credential
		if err = rows.Scan(&item.User.ID, &item.User.Account, &item.User.Role, &item.User.Status,
			&item.User.LifecycleNo, &item.Salt, &item.Hash, &item.AuthMethod); err != nil {
			return nil, err
		}
		users = append(users, item)
	}
	return users, rows.Err()
}

func (r Repository) Save(users []domain.Credential) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, item := range users {
		authMethod := item.AuthMethod
		if authMethod == "" {
			authMethod = "password"
		}
		_, err = tx.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash,auth_method)
		  VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET account=excluded.account, role=excluded.role,
		  password_salt=excluded.password_salt, password_hash=excluded.password_hash, auth_method=excluded.auth_method`,
			item.User.ID, item.User.Account, item.User.Role, item.Salt, item.Hash, authMethod)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(`INSERT INTO platform_account_lifecycles(user_id,lifecycle_no,started_at)
		  VALUES(?,?,unixepoch('subsec')*1000) ON CONFLICT(user_id,lifecycle_no) DO NOTHING`, item.User.ID, 1); err != nil {
			return err
		}
	}
	// Development seeds and legacy imports are written after migrations. If
	// either contains an administrator, close the one-time bootstrap now so a
	// later verified registration can never claim a second administrator role.
	if _, err = tx.Exec(`UPDATE identity_bootstrap
	  SET admin_bootstrap_completed=1,
	      admin_user_id=(SELECT id FROM platform_users WHERE role='admin' ORDER BY created_seq LIMIT 1),
	      completed_at=unixepoch('subsec')*1000
	  WHERE id=1 AND admin_bootstrap_completed=0
	    AND EXISTS(SELECT 1 FROM platform_users WHERE role='admin')`); err != nil {
		return err
	}
	return tx.Commit()
}

func (r Repository) FindCredential(account string) (domain.Credential, error) {
	var item domain.Credential
	err := r.DB.QueryRow(`SELECT id,account,role,CASE WHEN cancelled_at IS NOT NULL THEN 'cancelled' ELSE status END,
	  account_lifecycle_no,password_salt,password_hash,auth_method FROM platform_users WHERE account=?`, account).
		Scan(&item.User.ID, &item.User.Account, &item.User.Role, &item.User.Status,
			&item.User.LifecycleNo, &item.Salt, &item.Hash, &item.AuthMethod)
	return item, err
}

func (r Repository) ImportLegacy(path string) error {
	var count int
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM platform_users").Scan(&count); err != nil || count > 0 {
		return err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var users []domain.Credential
	if err = json.Unmarshal(data, &users); err != nil {
		return err
	}
	return r.Save(users)
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (r Repository) SaveSession(token string, user domain.User, expires time.Time) error {
	_, err := r.DB.Exec(`INSERT INTO platform_sessions(token_hash,user_id,expires_at) VALUES(?,?,?)
      ON CONFLICT(token_hash) DO UPDATE SET user_id=excluded.user_id, expires_at=excluded.expires_at`,
		tokenHash(token), user.ID, expires.UnixMilli())
	return err
}

func (r Repository) LoadSession(token string) (domain.User, time.Time, error) {
	var user domain.User
	var expires int64
	err := r.DB.QueryRow(`SELECT u.id,u.account,u.role,u.status,u.account_lifecycle_no,s.expires_at FROM platform_sessions s
	  JOIN platform_users u ON u.id=s.user_id
	  WHERE s.token_hash=? AND u.status='active' AND u.cancelled_at IS NULL`, tokenHash(token)).
		Scan(&user.ID, &user.Account, &user.Role, &user.Status, &user.LifecycleNo, &expires)
	return user, time.UnixMilli(expires), err
}

func (r Repository) DeleteSession(token string) error {
	_, err := r.DB.Exec("DELETE FROM platform_sessions WHERE token_hash=?", tokenHash(token))
	return err
}

func (r Repository) DeleteExpiredSessions(now time.Time) error {
	_, err := r.DB.Exec("DELETE FROM platform_sessions WHERE expires_at <= ?", now.UnixMilli())
	return err
}
