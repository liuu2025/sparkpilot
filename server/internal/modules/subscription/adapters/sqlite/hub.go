package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

const hubColumns = `seq,request_id,app_id,owner_user_id,owner_lifecycle_no,hub_user_id,code_hash,code_ciphertext,state,card_id,preview_json,result_json,error_code,entitlement_id,ledger_id`

func (r Repository) scanHub(row rowScanner) (domain.HubRedemption, error) {
	var v domain.HubRedemption
	var hash, cipher, preview, result string
	var entitlement, ledger sql.NullInt64
	err := row.Scan(&v.Seq, &v.RequestID, &v.AppID, &v.OwnerID, &v.Lifecycle, &v.UserID, &hash, &cipher, &v.State, &v.CardID, &preview, &result, &v.ErrorCode, &entitlement, &ledger)
	if err != nil {
		return v, err
	}
	v.Code, err = decryptCode(r.CodeKey, hash, cipher)
	if err != nil {
		return v, err
	}
	v.Preview = json.RawMessage(preview)
	v.Result = json.RawMessage(result)
	var p domain.HubPreview
	if json.Unmarshal(v.Preview, &p) == nil {
		v.Name = p.Snapshot.Name
		v.Days = p.Snapshot.Rule.Days
		v.Amount = p.Snapshot.Rule.Amount
	}
	if entitlement.Valid {
		v.EntitlementID = &entitlement.Int64
	}
	if ledger.Valid {
		v.LedgerID = &ledger.Int64
	}
	return v, nil
}
func (r Repository) PrepareHub(owner, app, code string, now time.Time) (domain.HubRedemption, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.HubRedemption{}, err
	}
	defer tx.Rollback()
	var lifecycle int
	if err = tx.QueryRow(`SELECT account_lifecycle_no FROM platform_users WHERE id=? AND status='active' AND cancelled_at IS NULL`, owner).Scan(&lifecycle); err != nil {
		return domain.HubRedemption{}, application.ErrCodeNotFound
	}
	hash := application.RedemptionCodeHash(code)
	existing, e := r.scanHub(tx.QueryRow(`SELECT `+hubColumns+` FROM hub_card_redemptions WHERE app_id=? AND code_hash=? AND (state<>'rejected' OR (owner_user_id=? AND owner_lifecycle_no=?)) ORDER BY CASE WHEN state='rejected' THEN 1 ELSE 0 END,seq DESC LIMIT 1`, app, hash, owner, lifecycle))
	if e == nil {
		if existing.OwnerID != owner || existing.Lifecycle != lifecycle {
			return domain.HubRedemption{}, application.ErrCodeUsed
		}
		if existing.State != "rejected" {
			return existing, nil
		}
	}
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return existing, e
	}
	var pending bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM hub_card_redemptions WHERE owner_user_id=? AND owner_lifecycle_no=? AND state IN ('prepared','submitting','confirmed','review'))`, owner, lifecycle).Scan(&pending); err != nil {
		return domain.HubRedemption{}, err
	}
	if pending {
		return domain.HubRedemption{}, application.ErrHubPending
	}
	if existing.RequestID != "" && existing.State == "rejected" {
		_, err = tx.Exec(`UPDATE hub_card_redemptions SET state='prepared',error_code='',preview_json='',result_json='',card_id='',retry_at=0,lease_until=0,updated_at=? WHERE request_id=? AND state='rejected'`, now.UnixMilli(), existing.RequestID)
		if err != nil {
			return existing, err
		}
		if err = tx.Commit(); err != nil {
			return existing, err
		}
		return r.GetHub(owner, app, existing.RequestID)
	}
	id, err := randomID()
	if err != nil {
		return domain.HubRedemption{}, err
	}
	cipher, err := encryptCode(r.CodeKey, hash, code)
	if err != nil {
		return domain.HubRedemption{}, err
	}
	userID := fmt.Sprintf("%s:%d", owner, lifecycle)
	_, err = tx.Exec(`INSERT INTO hub_card_redemptions(request_id,app_id,owner_user_id,owner_lifecycle_no,hub_user_id,code_hash,code_ciphertext,state,created_at,updated_at) VALUES(?,?,?,?,?,?,?,'prepared',?,?)`, id, app, owner, lifecycle, userID, hash, cipher, now.UnixMilli(), now.UnixMilli())
	if err != nil {
		return domain.HubRedemption{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.HubRedemption{}, err
	}
	return r.GetHub(owner, app, id)
}
func (r Repository) GetHub(owner, app, id string) (domain.HubRedemption, error) {
	return r.scanHub(r.DB.QueryRow(`SELECT `+hubColumns+` FROM hub_card_redemptions WHERE request_id=? AND owner_user_id=? AND app_id=?`, id, owner, app))
}
func (r Repository) ListHub(owner, app string) ([]domain.HubRedemption, error) {
	return r.hubRows(`SELECT `+hubColumns+` FROM hub_card_redemptions WHERE owner_user_id=? AND app_id=? AND owner_lifecycle_no=(SELECT account_lifecycle_no FROM platform_users WHERE id=?) ORDER BY seq DESC LIMIT 30`, owner, app, owner)
}
func (r Repository) AdminHub(admin, app string) ([]domain.HubRedemption, error) {
	if err := requireAdminDB(r.DB, admin); err != nil {
		return nil, err
	}
	rows, err := r.hubRows(`SELECT `+hubColumns+` FROM hub_card_redemptions WHERE app_id=? ORDER BY CASE WHEN state IN ('review','confirmed','submitting','prepared') THEN 0 ELSE 1 END,seq DESC LIMIT 100`, app)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if err = r.DB.QueryRow(`SELECT account FROM platform_users WHERE id=?`, rows[i].OwnerID).Scan(&rows[i].PlatformAccount); err != nil {
			return nil, err
		}
	}
	return rows, nil
}
func (r Repository) DueHub(app string, now time.Time) ([]domain.HubRedemption, error) {
	return r.hubRows(`SELECT `+hubColumns+` FROM hub_card_redemptions WHERE app_id=? AND state IN ('prepared','submitting','confirmed') AND retry_at<=? AND lease_until<=? ORDER BY seq LIMIT 5`, app, now.UnixMilli(), now.UnixMilli())
}
func (r Repository) hubRows(query string, args ...any) ([]domain.HubRedemption, error) {
	rows, err := r.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.HubRedemption{}
	for rows.Next() {
		v, e := r.scanHub(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r Repository) LeaseHub(id, lease string, now time.Time) (bool, error) {
	result, err := r.DB.Exec(`UPDATE hub_card_redemptions SET lease_owner=?,lease_until=? WHERE request_id=? AND state IN ('prepared','submitting','confirmed') AND ((lease_until<=? AND retry_at<=?) OR lease_owner=?)`, lease, now.Add(40*time.Second).UnixMilli(), id, now.UnixMilli(), now.UnixMilli(), lease)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
func (r Repository) SaveHub(v domain.HubRedemption, lease string, retry time.Time) error {
	until := time.Now().Add(40 * time.Second).UnixMilli()
	if v.ErrorCode != "" || v.State == "rejected" || v.State == "review" {
		until = 0
	}
	result, err := r.DB.Exec(`UPDATE hub_card_redemptions SET state=?,card_id=?,preview_json=?,result_json=?,error_code=?,retry_at=?,lease_until=?,updated_at=? WHERE request_id=? AND lease_owner=? AND lease_until>?`, v.State, v.CardID, string(v.Preview), string(v.Result), v.ErrorCode, retry.UnixMilli(), until, time.Now().UnixMilli(), v.RequestID, lease, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n != 1 {
		return errors.New("hub redemption lease lost")
	}
	return nil
}
func (r Repository) CreditHub(v domain.HubRedemption, lease string, now time.Time) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var resultJSON string
	err = tx.QueryRow(`SELECT result_json FROM hub_card_redemptions WHERE request_id=? AND state='confirmed' AND lease_owner=? AND lease_until>?`, v.RequestID, lease, now.UnixMilli()).Scan(&resultJSON)
	if err != nil {
		return err
	}
	var out domain.HubResult
	if err = json.Unmarshal([]byte(resultJSON), &out); err != nil {
		return err
	}
	var lifecycle int
	var cancelled sql.NullInt64
	if err = tx.QueryRow(`SELECT account_lifecycle_no,cancelled_at FROM platform_users WHERE id=?`, v.OwnerID).Scan(&lifecycle, &cancelled); err != nil {
		return err
	}
	if lifecycle != v.Lifecycle || cancelled.Valid {
		_, err = tx.Exec(`UPDATE hub_card_redemptions SET state='review',error_code='owner_lifecycle_ended',lease_until=0,updated_at=? WHERE request_id=?`, now.UnixMilli(), v.RequestID)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	// Inside this transaction, release the entitlement guard immediately before
	// posting. Any failure rolls back both the guard release and the credit.
	if _, err = tx.Exec(`UPDATE hub_card_redemptions SET state='credited',redemption_id=?,error_code='',lease_until=0,updated_at=? WHERE request_id=?`, out.ID, now.UnixMilli(), v.RequestID); err != nil {
		return err
	}
	if out.Snapshot.Rule.Type == "duration" {
		item, e := insertEntitlement(tx, v.OwnerID, "redemption_code", "", "duration", sql.NullInt64{Int64: out.Snapshot.Rule.Days, Valid: true}, sql.NullInt64{}, "", time.Unix(out.RedeemedAt, 0))
		if e != nil {
			return e
		}
		_, err = tx.Exec(`UPDATE hub_card_redemptions SET entitlement_id=? WHERE request_id=?`, item.ID, v.RequestID)
	} else {
		var balance int64
		err = tx.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id=? AND owner_lifecycle_no=?`, v.OwnerID, v.Lifecycle).Scan(&balance)
		if errors.Is(err, sql.ErrNoRows) {
			balance = 0
			err = nil
		}
		if err != nil {
			return err
		}
		amount := out.Snapshot.Rule.Amount
		if amount < 1 || balance > 9007199254740991-amount {
			return errors.New("quota balance overflow")
		}
		after := balance + amount
		_, err = tx.Exec(`INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES(?,?,?,?) ON CONFLICT(owner_user_id,owner_lifecycle_no) DO UPDATE SET balance=excluded.balance,updated_at=excluded.updated_at`, v.OwnerID, v.Lifecycle, after, now.UnixMilli())
		if err != nil {
			return err
		}
		res, e := tx.Exec(`INSERT INTO permanent_quota_ledger(owner_user_id,owner_lifecycle_no,change_type,delta,balance_before,balance_after,note,created_at) VALUES(?,?,'code_redemption',?,?,?,'中枢卡密兑换',?)`, v.OwnerID, v.Lifecycle, amount, balance, after, now.UnixMilli())
		if e != nil {
			return e
		}
		id, e := res.LastInsertId()
		if e != nil {
			return e
		}
		_, err = tx.Exec(`UPDATE hub_card_redemptions SET ledger_id=? WHERE request_id=?`, id, v.RequestID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
