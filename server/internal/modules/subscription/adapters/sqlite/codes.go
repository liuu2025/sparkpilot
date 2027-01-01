package sqlite

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"strings"
	"time"
)

func ParseCodeKey(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("SPARKPILOT_CARD_CODE_ENCRYPTION_KEY is required")
	}
	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		key, err = base64.RawStdEncoding.DecodeString(value)
	}
	if err != nil || len(key) != 32 {
		return nil, errors.New("SPARKPILOT_CARD_CODE_ENCRYPTION_KEY must be a base64-encoded 32-byte key")
	}
	return key, nil
}

func (r Repository) GenerateRedemptionCodes(adminID, tierCode string, durationDays, count int, codes []string, now time.Time) ([]domain.RedemptionCode, error) {
	if len(r.CodeKey) != 32 || len(codes) != count {
		return nil, application.ErrInvalidPackage
	}
	tier, ok := domain.NormalizePaidTier(tierCode)
	if !ok {
		return nil, application.ErrInvalidPackage
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return nil, err
	}
	if err = tierExistsAndEnabled(tx, tier); err != nil {
		return nil, err
	}
	var tierName string
	if err = tx.QueryRow(`SELECT display_name FROM plan_tier_configs WHERE tier_code=?`, tier).Scan(&tierName); err != nil {
		return nil, err
	}
	created := make([]domain.RedemptionCode, 0, len(codes))
	for _, code := range codes {
		id, idErr := randomID()
		if idErr != nil {
			return nil, idErr
		}
		hash := application.RedemptionCodeHash(code)
		ciphertext, encryptErr := encryptCode(r.CodeKey, hash, code)
		if encryptErr != nil {
			return nil, encryptErr
		}
		last4 := code[len(code)-4:]
		if _, err = tx.Exec(`INSERT INTO package_redemption_codes(
          id,code_hash,code_ciphertext,code_last4,tier_code,duration_days,created_by,created_at)
          VALUES(?,?,?,?,?,?,?,?)`, id, hash, ciphertext, last4, tier, durationDays, adminID, now.UTC().UnixMilli()); err != nil {
			return nil, err
		}
		created = append(created, domain.RedemptionCode{ID: id, MaskedCode: maskCode(last4), TierCode: tier, TierName: tierName, DurationDays: durationDays, Status: "unused", CreatedAt: now.UTC()})
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at)
      VALUES(?,'generate_redemption_codes',json_object('tier_code',?,'duration_days',?,'count',?),?)`,
		adminID, tier, durationDays, count, now.UTC().UnixMilli()); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return created, nil
}

func (r Repository) ListRedemptionCodes(adminID string, filter domain.RedemptionCodeFilter) (domain.RedemptionCodePage, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return domain.RedemptionCodePage{}, err
	}
	conditions := []string{"1=1"}
	args := []any{}
	if filter.Status != "" {
		conditions = append(conditions, "c.status=?")
		args = append(args, filter.Status)
	}
	if filter.TierCode != "" {
		conditions = append(conditions, "c.tier_code=?")
		args = append(args, filter.TierCode)
	}
	if filter.DurationDays != nil {
		conditions = append(conditions, "c.duration_days=?")
		args = append(args, *filter.DurationDays)
	}
	if filter.TargetAccount != "" {
		conditions = append(conditions, "c.redeemed_account=?")
		args = append(args, filter.TargetAccount)
	}
	if filter.CodeHash != "" {
		conditions = append(conditions, "c.code_hash=?")
		args = append(args, filter.CodeHash)
	}
	if filter.CreatedFrom != nil {
		conditions = append(conditions, "c.created_at>=?")
		args = append(args, filter.CreatedFrom.UTC().UnixMilli())
	}
	if filter.CreatedTo != nil {
		conditions = append(conditions, "c.created_at<?")
		args = append(args, filter.CreatedTo.UTC().UnixMilli())
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	var total int
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM package_redemption_codes c"+where, args...).Scan(&total); err != nil {
		return domain.RedemptionCodePage{}, err
	}
	queryArgs := append(append([]any{}, args...), filter.Limit, filter.Offset)
	rows, err := r.DB.Query(`SELECT c.id,c.code_last4,c.tier_code,COALESCE(t.display_name,c.tier_code),c.duration_days,c.status,c.created_at,
      COALESCE(c.redeemed_account,''),c.redeemed_lifecycle_no,c.redeemed_at,c.entitlement_id,c.revoked_at
      FROM package_redemption_codes c
      LEFT JOIN plan_tier_configs t ON t.tier_code=c.tier_code`+where+` ORDER BY c.created_at DESC,c.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return domain.RedemptionCodePage{}, err
	}
	defer rows.Close()
	page := domain.RedemptionCodePage{Codes: []domain.RedemptionCode{}, Total: total}
	for rows.Next() {
		item, scanErr := scanRedemptionCode(rows)
		if scanErr != nil {
			return domain.RedemptionCodePage{}, scanErr
		}
		page.Codes = append(page.Codes, item)
	}
	return page, rows.Err()
}

func (r Repository) RevealRedemptionCodes(adminID string, ids []string) ([]domain.RedemptionCode, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return nil, err
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for index, id := range ids {
		placeholders[index], args[index] = "?", id
	}
	rows, err := r.DB.Query(`SELECT c.id,c.code_hash,c.code_ciphertext,c.code_last4,c.tier_code,COALESCE(t.display_name,c.tier_code),c.duration_days,c.status,c.created_at,
      COALESCE(c.redeemed_account,''),c.redeemed_lifecycle_no,c.redeemed_at,c.entitlement_id,c.revoked_at
      FROM package_redemption_codes c
      LEFT JOIN plan_tier_configs t ON t.tier_code=c.tier_code
      WHERE c.id IN (`+strings.Join(placeholders, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.RedemptionCode{}
	for rows.Next() {
		var hash, ciphertext, last4 string
		var item domain.RedemptionCode
		var created int64
		var lifecycle, redeemedAt, entitlementID, revokedAt sql.NullInt64
		if err = rows.Scan(&item.ID, &hash, &ciphertext, &last4, &item.TierCode, &item.TierName, &item.DurationDays, &item.Status, &created,
			&item.RedeemedAccount, &lifecycle, &redeemedAt, &entitlementID, &revokedAt); err != nil {
			return nil, err
		}
		item.MaskedCode, item.CreatedAt = maskCode(last4), time.UnixMilli(created).UTC()
		setOptionalCodeFields(&item, lifecycle, redeemedAt, entitlementID, revokedAt)
		item.Code, err = decryptCode(r.CodeKey, hash, ciphertext)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r Repository) RedemptionCodeMessage(adminID, id string) (string, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return "", err
	}
	var hash, ciphertext, tierName string
	var days int
	if err := r.DB.QueryRow(`SELECT c.code_hash,c.code_ciphertext,COALESCE(t.display_name,c.tier_code),c.duration_days
      FROM package_redemption_codes c
      LEFT JOIN plan_tier_configs t ON t.tier_code=c.tier_code
      WHERE c.id=?`, id).
		Scan(&hash, &ciphertext, &tierName, &days); errors.Is(err, sql.ErrNoRows) {
		return "", application.ErrCodeNotFound
	} else if err != nil {
		return "", err
	}
	code, err := decryptCode(r.CodeKey, hash, ciphertext)
	if err != nil {
		return "", err
	}
	return application.RedemptionMessageForTier(tierName, days, code), nil
}

func (r Repository) RevokeRedemptionCode(adminID, id string, now time.Time) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return err
	}
	result, err := tx.Exec(`UPDATE package_redemption_codes SET status='revoked',revoked_by=?,revoked_at=?
      WHERE id=? AND status='unused'`, adminID, now.UTC().UnixMilli(), id)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		var status string
		if err = tx.QueryRow("SELECT status FROM package_redemption_codes WHERE id=?", id).Scan(&status); errors.Is(err, sql.ErrNoRows) {
			return application.ErrCodeNotFound
		} else if err != nil {
			return err
		}
		if status == "redeemed" {
			return application.ErrCodeUsed
		}
		return application.ErrCodeRevoked
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at)
      VALUES(?,'revoke_redemption_code',json_object('code_id',?),?)`, adminID, id, now.UTC().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

func (r Repository) RedeemCode(ownerID, code string, now time.Time) (domain.RedemptionResult, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.RedemptionResult{}, err
	}
	defer tx.Rollback()
	var account, userStatus string
	var lifecycle int
	if err = tx.QueryRow(`SELECT account,status,account_lifecycle_no FROM platform_users
      WHERE id=? AND cancelled_at IS NULL`, ownerID).Scan(&account, &userStatus, &lifecycle); err != nil || userStatus != "active" {
		return domain.RedemptionResult{}, application.ErrCodeNotFound
	}
	hash := application.RedemptionCodeHash(code)
	var id, status string
	var days int
	var tierCode string
	var redeemedBy sql.NullString
	var existingEntitlement sql.NullInt64
	err = tx.QueryRow(`SELECT id,status,duration_days,tier_code,redeemed_by,entitlement_id
      FROM package_redemption_codes WHERE code_hash=?`, hash).Scan(&id, &status, &days, &tierCode, &redeemedBy, &existingEntitlement)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RedemptionResult{}, application.ErrCodeNotFound
	}
	if err != nil {
		return domain.RedemptionResult{}, err
	}
	if status == "revoked" {
		return domain.RedemptionResult{}, application.ErrCodeRevoked
	}
	if status == "redeemed" {
		if !redeemedBy.Valid || redeemedBy.String != ownerID || !existingEntitlement.Valid {
			return domain.RedemptionResult{}, application.ErrCodeUsed
		}
		item, loadErr := entitlementByID(tx, existingEntitlement.Int64, now)
		if loadErr != nil {
			return domain.RedemptionResult{}, loadErr
		}
		return domain.RedemptionResult{Entitlement: item, AlreadyRedeemed: true}, tx.Commit()
	}
	duration := sql.NullInt64{Int64: int64(days), Valid: true}
	item, err := insertEntitlementWithTier(tx, ownerID, "redemption_code", "", tierCode, "duration", duration, sql.NullInt64{}, "", now)
	if err != nil {
		return domain.RedemptionResult{}, err
	}
	result, err := tx.Exec(`UPDATE package_redemption_codes SET status='redeemed',redeemed_by=?,redeemed_account=?,
      redeemed_lifecycle_no=?,redeemed_at=?,entitlement_id=? WHERE id=? AND status='unused'`,
		ownerID, account, lifecycle, now.UTC().UnixMilli(), item.ID, id)
	if err != nil {
		return domain.RedemptionResult{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		if err != nil {
			return domain.RedemptionResult{}, err
		}
		return domain.RedemptionResult{}, application.ErrCodeUsed
	}
	if err = tx.Commit(); err != nil {
		return domain.RedemptionResult{}, err
	}
	return domain.RedemptionResult{Entitlement: item}, nil
}

func entitlementByID(tx *sql.Tx, id int64, now time.Time) (domain.Entitlement, error) {
	return scanEntitlement(tx.QueryRow(`SELECT id,source,COALESCE(offer_id,''),validity_type,duration_days,starts_at,expires_at,tier_code
      FROM package_entitlements WHERE id=?`, id), now)
}

func scanRedemptionCode(row rowScanner) (domain.RedemptionCode, error) {
	var item domain.RedemptionCode
	var last4 string
	var created int64
	var lifecycle, redeemedAt, entitlementID, revokedAt sql.NullInt64
	err := row.Scan(&item.ID, &last4, &item.TierCode, &item.TierName, &item.DurationDays, &item.Status, &created, &item.RedeemedAccount,
		&lifecycle, &redeemedAt, &entitlementID, &revokedAt)
	item.MaskedCode, item.CreatedAt = maskCode(last4), time.UnixMilli(created).UTC()
	setOptionalCodeFields(&item, lifecycle, redeemedAt, entitlementID, revokedAt)
	return item, err
}

func setOptionalCodeFields(item *domain.RedemptionCode, lifecycle, redeemedAt, entitlementID, revokedAt sql.NullInt64) {
	if lifecycle.Valid {
		value := int(lifecycle.Int64)
		item.RedeemedLifecycleNo = &value
	}
	if redeemedAt.Valid {
		value := time.UnixMilli(redeemedAt.Int64).UTC()
		item.RedeemedAt = &value
	}
	if entitlementID.Valid {
		value := entitlementID.Int64
		item.EntitlementID = &value
	}
	if revokedAt.Valid {
		value := time.UnixMilli(revokedAt.Int64).UTC()
		item.RevokedAt = &value
	}
}

func maskCode(last4 string) string { return "SPK-••••-••••-••••-" + last4 }

func requireAdminDB(db *sql.DB, adminID string) error {
	var allowed bool
	if err := db.QueryRow("SELECT role='admin' AND status='active' AND cancelled_at IS NULL FROM platform_users WHERE id=?", adminID).Scan(&allowed); err != nil || !allowed {
		return application.ErrAdminRequired
	}
	return nil
}

func encryptCode(key []byte, hash, code string) (string, error) {
	gcm, err := codeGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	payload := gcm.Seal(nonce, nonce, []byte(code), []byte(hash))
	return "v1:" + base64.RawStdEncoding.EncodeToString(payload), nil
}

func decryptCode(key []byte, hash, value string) (string, error) {
	if !strings.HasPrefix(value, "v1:") {
		return "", errors.New("unsupported redemption code encryption version")
	}
	payload, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(value, "v1:"))
	if err != nil {
		return "", err
	}
	gcm, err := codeGCM(key)
	if err != nil {
		return "", err
	}
	if len(payload) < gcm.NonceSize() {
		return "", errors.New("invalid redemption code ciphertext")
	}
	nonce, ciphertext := payload[:gcm.NonceSize()], payload[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(hash))
	if err != nil {
		return "", fmt.Errorf("decrypt redemption code: %w", err)
	}
	return string(plain), nil
}

func codeGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("redemption code encryption key is unavailable")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
