package sqlite

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
	"strings"
	"time"
)

const luckyAccountDigits = "12356789"

func randomDigits(length int) (string, error) {
	max := big.NewInt(int64(len(luckyAccountDigits)))
	buf := make([]byte, length)
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = luckyAccountDigits[n.Int64()]
	}
	return string(buf), nil
}

func generateUniqueAccount(tx *sql.Tx) (string, error) {
	for _, length := range []int{4, 5, 6} {
		attempts := 64
		if length > 4 {
			attempts = 128
		}
		for i := 0; i < attempts; i++ {
			candidate, err := randomDigits(length)
			if err != nil {
				return "", err
			}
			var exists int
			err = tx.QueryRow(`SELECT 1 FROM platform_users WHERE account=? LIMIT 1`, candidate).Scan(&exists)
			if errors.Is(err, sql.ErrNoRows) {
				return candidate, nil
			}
			if err != nil {
				return "", err
			}
		}
	}
	return "", errors.New("failed to allocate unique platform account number")
}

func (r Repository) RegisterVerified(input domain.VerifiedRegistration, userID string, now time.Time) (domain.User, bool, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.User{}, false, err
	}
	defer tx.Rollback()
	user, registered, err := registerVerifiedTx(tx, input, userID, now)
	if err != nil {
		return domain.User{}, false, err
	}
	if err = tx.Commit(); err != nil {
		return domain.User{}, false, err
	}
	return user, registered, nil
}
func registerVerifiedTx(tx *sql.Tx, input domain.VerifiedRegistration, userID string, now time.Time) (domain.User, bool, error) {
	var existing domain.User
	var cancelledAt sql.NullInt64
	err := tx.QueryRow(`SELECT u.id,u.account,u.role,u.status,u.account_lifecycle_no,u.cancelled_at FROM platform_external_identities e
	  JOIN platform_users u ON u.id=e.user_id WHERE e.provider=? AND e.subject=?`, input.Provider, input.Subject).
		Scan(&existing.ID, &existing.Account, &existing.Role, &existing.Status, &existing.LifecycleNo, &cancelledAt)
	if err == nil {
		if !cancelledAt.Valid {
			return existing, false, nil
		}
		nextLifecycle := existing.LifecycleNo + 1
		if _, err = tx.Exec(`UPDATE platform_users SET status='active',account_lifecycle_no=?,cancelled_at=NULL,
		  disabled_at=NULL,disabled_by=NULL,disabled_reason='' WHERE id=?`, nextLifecycle, existing.ID); err != nil {
			return domain.User{}, false, err
		}
		if _, err = tx.Exec(`INSERT INTO platform_account_lifecycles(user_id,lifecycle_no,started_at) VALUES(?,?,?)`,
			existing.ID, nextLifecycle, now.UTC().UnixMilli()); err != nil {
			return domain.User{}, false, err
		}
		existing.Status, existing.LifecycleNo = "active", nextLifecycle
		return existing, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, false, err
	}
	account := input.Account
	if account == "" {
		account, err = generateUniqueAccount(tx)
		if err != nil {
			return domain.User{}, false, err
		}
	}
	user := domain.User{ID: userID, Account: account, Role: "user", Status: "active", LifecycleNo: 1}
	if _, err = tx.Exec(`INSERT INTO platform_users(id,account,role,status,password_salt,password_hash,auth_method)
	  VALUES(?,?,?,'active','','','external')`, user.ID, user.Account, user.Role); err != nil {
		if strings.Contains(err.Error(), "platform_users.account") {
			return domain.User{}, false, application.ErrAccountExists
		}
		return domain.User{}, false, err
	}
	if _, err = tx.Exec(`INSERT INTO platform_external_identities(provider,subject,user_id,verified_at) VALUES(?,?,?,?)`,
		input.Provider, input.Subject, user.ID, now.UTC().UnixMilli()); err != nil {
		return domain.User{}, false, err
	}
	result, err := tx.Exec(`UPDATE identity_bootstrap SET admin_bootstrap_completed=1,admin_user_id=?,completed_at=?
		  WHERE id=1 AND admin_bootstrap_completed=0`, user.ID, now.UTC().UnixMilli())
	if err != nil {
		return domain.User{}, false, err
	}
	if changed, _ := result.RowsAffected(); changed == 1 {
		user.Role = "admin"
		if _, err = tx.Exec("UPDATE platform_users SET role='admin' WHERE id=?", user.ID); err != nil {
			return domain.User{}, false, err
		}
		if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,details_json,created_at)
		  VALUES(?,'bootstrap_administrator',?,json_object('provider',?,'account',?),?)`,
			user.ID, user.ID, input.Provider, user.Account, now.UTC().UnixMilli()); err != nil {
			return domain.User{}, false, err
		}
	}
	return user, true, nil
}
