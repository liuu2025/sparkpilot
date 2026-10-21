package sqlite

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
	"sparkpilot/server/internal/platform/hubsecret"
	"time"
)

type LoginStore struct {
	DB  *sql.DB
	Box *hubsecret.Box
}

func (s LoginStore) FindLogin(project, browser, flow string, now time.Time) (application.LoginAttempt, error) {
	var id, payload string
	err := s.DB.QueryRow(`SELECT id,payload FROM hub_login_attempts WHERE project=? AND browser_hash=? AND flow=? AND expires_at>? ORDER BY created_at DESC LIMIT 1`, project, application.LoginBrowserHash(browser), flow, now.UnixMilli()).Scan(&id, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return application.LoginAttempt{}, application.ErrAttemptNotFound
	}
	if err != nil {
		return application.LoginAttempt{}, err
	}
	return s.decode(id, payload)
}

func loginRandom() (string, error) {
	raw := make([]byte, 32)
	_, err := rand.Read(raw)
	return hex.EncodeToString(raw), err
}
func (s LoginStore) decode(id, payload string) (application.LoginAttempt, error) {
	var a application.LoginAttempt
	plain, err := s.Box.Open(id, payload)
	if err != nil {
		return a, err
	}
	err = json.Unmarshal(plain, &a)
	return a, err
}
func (s LoginStore) encode(a application.LoginAttempt) (string, error) {
	raw, err := json.Marshal(a)
	if err != nil {
		return "", err
	}
	return s.Box.Seal(a.ID, raw)
}
func (s LoginStore) PrepareLogin(project, browser, owner, flow, code string, purpose domain.VerificationPurpose, now time.Time) (application.LoginAttempt, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return application.LoginAttempt{}, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`DELETE FROM hub_login_attempts WHERE expires_at<? AND lease_until<?`, now.UnixMilli(), now.UnixMilli()); err != nil {
		return application.LoginAttempt{}, err
	}
	var id, payload string
	hash := application.LoginBrowserHash(browser)
	err = tx.QueryRow(`SELECT id,payload FROM hub_login_attempts WHERE project=? AND browser_hash=? AND purpose=? AND owner_user_id=? AND flow=? AND expires_at>? ORDER BY created_at DESC LIMIT 1`, project, hash, string(purpose), owner, flow, now.UnixMilli()).Scan(&id, &payload)
	if err == nil {
		a, e := s.decode(id, payload)
		if e != nil {
			return a, e
		}
		if a.State != "expired" && (a.State != "completed" || flow == "universal" && a.Code == code) {
			if flow == "universal" && a.Code != code {
				return a, application.ErrAttemptIntegrity
			}
			return a, nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return application.LoginAttempt{}, err
	}
	id, err = loginRandom()
	if err != nil {
		return application.LoginAttempt{}, err
	}
	request, err := loginRandom()
	if err != nil {
		return application.LoginAttempt{}, err
	}
	tag, err := loginRandom()
	if err != nil {
		return application.LoginAttempt{}, err
	}
	a := application.LoginAttempt{ID: id, Project: project, BrowserHash: hash, OwnerID: owner, Flow: flow, Code: code, Purpose: purpose, RequestID: request, SessionTag: tag, ExpireSeconds: 180, State: "creating", CreatedAt: now.Unix(), ExpiresAt: now.Add(900 * time.Second).Unix(), RecoveryUntil: now.Add(900 * time.Second).Unix()}
	// A universal code can be reused by the hub after its original result TTL.
	// Bound uncertain retries to 300 seconds from the first local submission.
	if flow == "universal" {
		a.ExpiresAt = now.Add(300 * time.Second).Unix()
		a.RecoveryUntil = a.ExpiresAt
	}
	payload, err = s.encode(a)
	if err != nil {
		return a, err
	}
	_, err = tx.Exec(`INSERT INTO hub_login_attempts(id,project,browser_hash,purpose,owner_user_id,flow,state,payload,expires_at,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, id, project, hash, string(purpose), owner, flow, a.State, payload, a.RecoveryUntil*1000, now.UnixMilli())
	if err != nil {
		return a, err
	}
	return a, tx.Commit()
}
func (s LoginStore) LoadLogin(id string) (application.LoginAttempt, error) {
	var payload string
	err := s.DB.QueryRow(`SELECT payload FROM hub_login_attempts WHERE id=?`, id).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return application.LoginAttempt{}, application.ErrAttemptNotFound
	}
	if err != nil {
		return application.LoginAttempt{}, err
	}
	return s.decode(id, payload)
}
func (s LoginStore) ClaimLogin(id, lease string, now time.Time) (bool, error) {
	res, err := s.DB.Exec(`UPDATE hub_login_attempts SET lease_owner=?,lease_until=? WHERE id=? AND state NOT IN ('completed','expired') AND lease_until<=?`, lease, now.Add(30*time.Second).UnixMilli(), id, now.UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
func (s LoginStore) SaveLogin(a application.LoginAttempt, lease string) error {
	payload, err := s.encode(a)
	if err != nil {
		return err
	}
	res, err := s.DB.Exec(`UPDATE hub_login_attempts SET state=?,payload=?,expires_at=?,lease_until=0 WHERE id=? AND lease_owner=? AND lease_until>?`, a.State, payload, a.RecoveryUntil*1000, a.ID, lease, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return errors.New("login attempt lease lost")
	}
	return nil
}
func (s LoginStore) CompleteLogin(a application.LoginAttempt, lease string, now time.Time) (application.LoginAttempt, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return a, err
	}
	defer tx.Rollback()
	var payload string
	err = tx.QueryRow(`SELECT payload FROM hub_login_attempts WHERE id=? AND lease_owner=? AND lease_until>? AND state NOT IN ('completed','expired')`, a.ID, lease, now.UnixMilli()).Scan(&payload)
	if err != nil {
		return a, err
	}
	stored, err := s.decode(a.ID, payload)
	if err != nil {
		return a, err
	}
	if stored.RequestID != a.RequestID || stored.SessionTag != a.SessionTag || stored.BrowserHash != a.BrowserHash || stored.Project != a.Project || stored.OwnerID != a.OwnerID || stored.Purpose != a.Purpose || stored.Flow != a.Flow || a.Subject == "" || now.Unix() >= a.ResultUntil {
		return a, application.ErrAttemptIntegrity
	}
	if a.Purpose == domain.PurposeLogin {
		userID, e := loginRandom()
		if e != nil {
			return a, e
		}
		user, registered, e := registerVerifiedTx(tx, domain.VerifiedRegistration{Provider: "wechat_mp", Subject: a.Subject}, userID, now)
		if e != nil {
			return a, e
		}
		if user.Status != "active" {
			return a, application.ErrAccountDisabled
		}
		token, e := loginRandom()
		if e != nil {
			return a, e
		}
		if _, e = tx.Exec(`INSERT INTO platform_sessions(token_hash,user_id,expires_at) VALUES(?,?,?)`, tokenHash(token), user.ID, now.Add(application.SessionIdleTimeout).UnixMilli()); e != nil {
			return a, e
		}
		a.User = &user
		a.Registered = registered
		a.SessionToken = token
	} else {
		if err = cancelVerifiedTx(tx, a.OwnerID, "wechat_mp", a.Subject, now); err != nil {
			return a, err
		}
	}
	a.State = "completed"
	a.Subject = ""
	a.PollToken = ""
	a.RecoveryUntil = now.Add(5 * time.Minute).Unix()
	payload, err = s.encode(a)
	if err != nil {
		return a, err
	}
	_, err = tx.Exec(`UPDATE hub_login_attempts SET state=?,payload=?,expires_at=?,lease_until=0 WHERE id=? AND lease_owner=?`, a.State, payload, a.RecoveryUntil*1000, a.ID, lease)
	if err != nil {
		return a, err
	}
	return a, tx.Commit()
}
