package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"strings"
	"time"
)

func maskQuotaCode(last4 string) string { return "SPQ-••••-••••-••••-" + last4 }
func (r Repository) GenerateQuotaCodes(adminID string, amount, count int, codes []string, now time.Time) ([]domain.QuotaRedemptionCode, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return nil, err
	}
	out := []domain.QuotaRedemptionCode{}
	for _, code := range codes {
		id, e := randomID()
		if e != nil {
			return nil, e
		}
		hash := application.RedemptionCodeHash(code)
		cipher, e := encryptCode(r.CodeKey, hash, code)
		if e != nil {
			return nil, e
		}
		last := code[len(code)-4:]
		_, e = tx.Exec(`INSERT INTO quota_redemption_codes(id,code_hash,code_ciphertext,code_last4,amount,created_by,created_at) VALUES(?,?,?,?,?,?,?)`, id, hash, cipher, last, amount, adminID, now.UTC().UnixMilli())
		if e != nil {
			return nil, e
		}
		out = append(out, domain.QuotaRedemptionCode{ID: id, MaskedCode: maskQuotaCode(last), Amount: amount, Status: "unused", CreatedAt: now.UTC()})
	}
	_, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at) VALUES(?,'generate_quota_codes',json_object('amount',?,'count',?),?)`, adminID, amount, count, now.UTC().UnixMilli())
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}
func quotaCodeScan(row rowScanner) (domain.QuotaRedemptionCode, error) {
	var v domain.QuotaRedemptionCode
	var last string
	var created int64
	var redeemed, revoked sql.NullInt64
	err := row.Scan(&v.ID, &last, &v.Amount, &v.Status, &created, &v.RedeemedAccount, &redeemed, &revoked)
	v.MaskedCode = maskQuotaCode(last)
	v.CreatedAt = time.UnixMilli(created).UTC()
	if redeemed.Valid {
		t := time.UnixMilli(redeemed.Int64).UTC()
		v.RedeemedAt = &t
	}
	if revoked.Valid {
		t := time.UnixMilli(revoked.Int64).UTC()
		v.RevokedAt = &t
	}
	return v, err
}
func (r Repository) ListQuotaCodes(adminID string, f domain.QuotaCodeFilter) (domain.QuotaCodePage, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return domain.QuotaCodePage{}, err
	}
	c := []string{"1=1"}
	a := []any{}
	if f.Status != "" {
		c = append(c, "status=?")
		a = append(a, f.Status)
	}
	if f.TargetAccount != "" {
		c = append(c, "redeemed_account=?")
		a = append(a, f.TargetAccount)
	}
	if f.CodeHash != "" {
		c = append(c, "code_hash=?")
		a = append(a, f.CodeHash)
	}
	where := " WHERE " + strings.Join(c, " AND ")
	p := domain.QuotaCodePage{Codes: []domain.QuotaRedemptionCode{}}
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM quota_redemption_codes`+where, a...).Scan(&p.Total); err != nil {
		return p, err
	}
	a = append(a, f.Limit, f.Offset)
	rows, err := r.DB.Query(`SELECT id,code_last4,amount,status,created_at,COALESCE(redeemed_account,''),redeemed_at,revoked_at FROM quota_redemption_codes`+where+` ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, a...)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		v, e := quotaCodeScan(rows)
		if e != nil {
			return p, e
		}
		p.Codes = append(p.Codes, v)
	}
	return p, rows.Err()
}
func (r Repository) RevealQuotaCodes(adminID string, ids []string) ([]domain.QuotaRedemptionCode, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return nil, err
	}
	out := []domain.QuotaRedemptionCode{}
	for _, id := range ids {
		var hash, cipher string
		row := r.DB.QueryRow(`SELECT id,code_last4,amount,status,created_at,COALESCE(redeemed_account,''),redeemed_at,revoked_at,code_hash,code_ciphertext FROM quota_redemption_codes WHERE id=?`, id)
		var v domain.QuotaRedemptionCode
		var last string
		var created int64
		var redeemed, revoked sql.NullInt64
		if err := row.Scan(&v.ID, &last, &v.Amount, &v.Status, &created, &v.RedeemedAccount, &redeemed, &revoked, &hash, &cipher); err != nil {
			return nil, err
		}
		v.MaskedCode = maskQuotaCode(last)
		v.CreatedAt = time.UnixMilli(created).UTC()
		v.Code, _ = decryptCode(r.CodeKey, hash, cipher)
		if redeemed.Valid {
			t := time.UnixMilli(redeemed.Int64).UTC()
			v.RedeemedAt = &t
		}
		if revoked.Valid {
			t := time.UnixMilli(revoked.Int64).UTC()
			v.RevokedAt = &t
		}
		out = append(out, v)
	}
	return out, nil
}
func (r Repository) QuotaCodeMessage(adminID, id string) (string, error) {
	codes, err := r.RevealQuotaCodes(adminID, []string{id})
	if err != nil || len(codes) != 1 {
		return "", application.ErrCodeNotFound
	}
	v := codes[0]
	return fmt.Sprintf("这是一个%d条永久发送额度卡密：%s。兑换步骤：进入“我的”，打开“我的套餐”，找到“兑换卡密”，粘贴后点击“立即兑换”。你可以只复制卡密，也可以将本条完整消息复制到兑换框，系统会自动识别卡密。", v.Amount, v.Code), nil
}
func (r Repository) RevokeQuotaCode(adminID, id string, now time.Time) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return err
	}
	res, err := tx.Exec(`UPDATE quota_redemption_codes SET status='revoked',revoked_by=?,revoked_at=? WHERE id=? AND status='unused'`, adminID, now.UTC().UnixMilli(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return application.ErrCodeUsed
	}
	return tx.Commit()
}
func (r Repository) RedeemQuotaCode(ownerID, code string, now time.Time) (domain.QuotaRedemptionResult, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.QuotaRedemptionResult{}, err
	}
	defer tx.Rollback()
	hash := application.RedemptionCodeHash(code)
	var id, status, redeemedBy string
	var amount int
	err = tx.QueryRow(`SELECT id,amount,status,COALESCE(redeemed_by,'') FROM quota_redemption_codes WHERE code_hash=?`, hash).Scan(&id, &amount, &status, &redeemedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.QuotaRedemptionResult{}, application.ErrCodeNotFound
	}
	if err != nil {
		return domain.QuotaRedemptionResult{}, err
	}
	var account string
	var lifecycle int
	if err = tx.QueryRow(`SELECT account,account_lifecycle_no FROM platform_users WHERE id=? AND status='active' AND cancelled_at IS NULL`, ownerID).Scan(&account, &lifecycle); err != nil {
		return domain.QuotaRedemptionResult{}, err
	}
	var balance int
	err = tx.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id=? AND owner_lifecycle_no=?`, ownerID, lifecycle).Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		balance, err = 0, nil
	}
	if err != nil {
		return domain.QuotaRedemptionResult{}, err
	}
	if status == "redeemed" && redeemedBy == ownerID {
		return domain.QuotaRedemptionResult{Amount: amount, Balance: balance, AlreadyRedeemed: true}, nil
	}
	if status == "revoked" {
		return domain.QuotaRedemptionResult{}, application.ErrCodeRevoked
	}
	if status != "unused" {
		return domain.QuotaRedemptionResult{}, application.ErrCodeUsed
	}
	after := balance + amount
	_, err = tx.Exec(`INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES(?,?,?,?) ON CONFLICT(owner_user_id,owner_lifecycle_no) DO UPDATE SET balance=excluded.balance,updated_at=excluded.updated_at`, ownerID, lifecycle, after, now.UTC().UnixMilli())
	if err != nil {
		return domain.QuotaRedemptionResult{}, err
	}
	res, err := tx.Exec(`INSERT INTO permanent_quota_ledger(owner_user_id,owner_lifecycle_no,change_type,delta,balance_before,balance_after,note,created_at) VALUES(?,?,'code_redemption',?,?,?,'额度卡密兑换',?)`, ownerID, lifecycle, amount, balance, after, now.UTC().UnixMilli())
	if err != nil {
		return domain.QuotaRedemptionResult{}, err
	}
	ledger, _ := res.LastInsertId()
	res, err = tx.Exec(`UPDATE quota_redemption_codes SET status='redeemed',redeemed_by=?,redeemed_account=?,redeemed_lifecycle_no=?,redeemed_at=?,ledger_id=? WHERE id=? AND status='unused'`, ownerID, account, lifecycle, now.UTC().UnixMilli(), ledger, id)
	if err != nil {
		return domain.QuotaRedemptionResult{}, err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.QuotaRedemptionResult{}, application.ErrCodeUsed
	}
	if err = tx.Commit(); err != nil {
		return domain.QuotaRedemptionResult{}, err
	}
	return domain.QuotaRedemptionResult{Amount: amount, Balance: after}, nil
}
