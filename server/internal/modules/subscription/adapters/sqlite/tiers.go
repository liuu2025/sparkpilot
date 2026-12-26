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

type queryable interface {
	QueryRow(string, ...any) *sql.Row
	Query(string, ...any) (*sql.Rows, error)
}

const tierEffectiveCols = `t.tier_code,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.display_name ELSE t.display_name END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.daily_target_limit ELSE t.daily_target_limit END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.daily_scheduled_runs ELSE t.daily_scheduled_runs END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.max_douyin_accounts ELSE t.max_douyin_accounts END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.queue_priority ELSE t.queue_priority END,
  t.is_default,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.enabled ELSE t.enabled END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.sort_order ELSE t.sort_order END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.created_at ELSE t.updated_at END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at>? THEN s.effective_at ELSE NULL END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at>? THEN s.display_name ELSE NULL END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at>? THEN s.daily_target_limit ELSE NULL END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at>? THEN s.daily_scheduled_runs ELSE NULL END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at>? THEN s.max_douyin_accounts ELSE NULL END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at>? THEN s.queue_priority ELSE NULL END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at>? THEN s.enabled ELSE NULL END,
  CASE WHEN s.effective_at IS NOT NULL AND s.effective_at>? THEN s.sort_order ELSE NULL END`

func repeatTimeArgs(ms int64) []any {
	return []any{ms, ms, ms, ms, ms, ms, ms, ms, ms, ms, ms, ms, ms, ms, ms, ms}
}

func scanPlanTier(row rowScanner, includeUsage bool) (domain.PlanTierConfig, error) {
	var cfg domain.PlanTierConfig
	var updated int64
	var isDefault, enabled int
	var pEff, pLimit, pRuns, pAcc, pPrio, pEnabled, pSort sql.NullInt64
	var pName sql.NullString
	dest := []any{
		&cfg.TierCode, &cfg.DisplayName, &cfg.DailyTargetLimit,
		&cfg.DailyScheduledRuns, &cfg.MaxDouyinAccounts, &cfg.QueuePriority,
		&isDefault, &enabled, &cfg.SortOrder, &updated,
		&pEff, &pName, &pLimit, &pRuns, &pAcc, &pPrio, &pEnabled, &pSort,
	}
	if includeUsage {
		dest = append(dest, &cfg.UsageCount)
	}
	if err := row.Scan(dest...); err != nil {
		return domain.PlanTierConfig{}, err
	}
	cfg.IsDefault = isDefault == 1
	cfg.Enabled = enabled == 1
	cfg.UpdatedAt = time.UnixMilli(updated).UTC()
	if pEff.Valid {
		cfg.PendingChange = &domain.PlanTierPendingChange{
			DisplayName:        pName.String,
			DailyTargetLimit:   int(pLimit.Int64),
			DailyScheduledRuns: int(pRuns.Int64),
			MaxDouyinAccounts:  int(pAcc.Int64),
			QueuePriority:      int(pPrio.Int64),
			Enabled:            pEnabled.Int64 == 1,
			SortOrder:          int(pSort.Int64),
			EffectiveAt:        time.UnixMilli(pEff.Int64).UTC(),
		}
	}
	return cfg, nil
}

func loadTierConfig(q queryable, code string, at time.Time) (domain.PlanTierConfig, error) {
	ms := at.UTC().UnixMilli()
	args := append(repeatTimeArgs(ms), code)
	row := q.QueryRow(`SELECT `+tierEffectiveCols+`
	  FROM plan_tier_configs t
	  LEFT JOIN plan_tier_scheduled_changes s ON s.tier_code=t.tier_code
	  WHERE t.tier_code=?`, args...)
	cfg, err := scanPlanTier(row, false)
	if errors.Is(err, sql.ErrNoRows) {
		if code == domain.TierFree {
			return domain.PlanTierConfig{TierCode: domain.TierFree, DisplayName: "免费版", DailyTargetLimit: 5, DailyScheduledRuns: 1, MaxDouyinAccounts: 1, QueuePriority: 10, IsDefault: true, Enabled: true}, nil
		}
		return domain.PlanTierConfig{TierCode: code, DisplayName: domain.TierDisplayName(code), DailyTargetLimit: domain.LegacyDailyTargetLimit, DailyScheduledRuns: 2, MaxDouyinAccounts: 2, QueuePriority: 50, Enabled: true}, nil
	}
	return cfg, err
}

func listAllTierConfigs(q queryable, enabledOnly bool, at time.Time) ([]domain.PlanTierConfig, error) {
	ms := at.UTC().UnixMilli()
	args := repeatTimeArgs(ms)
	where := ""
	if enabledOnly {
		where = " WHERE (CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.enabled ELSE t.enabled END)=1"
		args = append(args, ms)
	}
	rows, err := q.Query(`SELECT `+tierEffectiveCols+`
	  FROM plan_tier_configs t
	  LEFT JOIN plan_tier_scheduled_changes s ON s.tier_code=t.tier_code`+where+`
	  ORDER BY t.is_default DESC, (CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.sort_order ELSE t.sort_order END) ASC, t.tier_code ASC`,
		append(args, ms)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PlanTierConfig, 0, 4)
	for rows.Next() {
		cfg, scanErr := scanPlanTier(rows, false)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func listAdminTierConfigsWithUsage(q queryable, at time.Time) ([]domain.PlanTierConfig, error) {
	ms := at.UTC().UnixMilli()
	args := append(repeatTimeArgs(ms), ms)
	rows, err := q.Query(`SELECT `+tierEffectiveCols+`,
	  (SELECT COUNT(*) FROM package_entitlements e WHERE e.tier_code=t.tier_code)
	  + (SELECT COUNT(*) FROM package_offers o WHERE o.tier_code=t.tier_code)
	  + (SELECT COUNT(*) FROM package_redemption_codes c WHERE c.tier_code=t.tier_code)
	  + (SELECT COUNT(*) FROM long_term_authorizations l WHERE l.tier_code=t.tier_code) AS usage_count
	  FROM plan_tier_configs t
	  LEFT JOIN plan_tier_scheduled_changes s ON s.tier_code=t.tier_code
	  ORDER BY t.is_default DESC, (CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.sort_order ELSE t.sort_order END) ASC, t.tier_code ASC`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PlanTierConfig, 0, 4)
	for rows.Next() {
		cfg, scanErr := scanPlanTier(rows, true)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func resolveEffectiveTier(q queryable, ownerID string, at time.Time) (domain.PlanTierConfig, bool, bool, error) {
	var role string
	var lifecycle int
	if err := q.QueryRow(`SELECT role,account_lifecycle_no FROM platform_users WHERE id=?`, ownerID).Scan(&role, &lifecycle); err != nil {
		return domain.PlanTierConfig{}, false, false, err
	}
	if role == "admin" {
		return domain.PlanTierConfig{
			TierCode:           domain.TierAdmin,
			DisplayName:        "管理员",
			DailyTargetLimit:   0,
			DailyScheduledRuns: 2,
			MaxDouyinAccounts:  2,
			QueuePriority:      100,
			Enabled:            true,
		}, true, true, nil
	}
	nowMS := at.UTC().UnixMilli()
	// Load all currently active paid tiers for this user (even if a tier was later disabled,
	// existing holders keep their benefits until expiry).
	rows, err := q.Query(`SELECT DISTINCT tier_code, 0 AS is_lt FROM package_entitlements
	  WHERE owner_user_id=? AND starts_at<=? AND expires_at>? AND terminated_at IS NULL
	  UNION
	  SELECT DISTINCT tier_code, 1 AS is_lt FROM long_term_authorizations
	  WHERE owner_user_id=? AND owner_lifecycle_no=? AND revoked_at IS NULL`,
		ownerID, nowMS, nowMS, ownerID, lifecycle)
	if err != nil {
		return domain.PlanTierConfig{}, false, false, err
	}
	activePaid := make(map[string]bool)
	longTerm := false
	for rows.Next() {
		var code string
		var isLT int
		if err = rows.Scan(&code, &isLT); err != nil {
			rows.Close()
			return domain.PlanTierConfig{}, false, false, err
		}
		if code != "" && code != domain.TierFree {
			activePaid[code] = true
			if isLT == 1 {
				longTerm = true
			}
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return domain.PlanTierConfig{}, false, false, err
	}

	freeCfg, err := loadTierConfig(q, domain.TierFree, at)
	if err != nil {
		return domain.PlanTierConfig{}, false, false, err
	}
	effective := freeCfg
	bestPriority := -1
	bestNameCode := domain.TierFree

	// Always include 'free' plus every active paid tier, taking per-field MAX() independently.
	for code := range activePaid {
		cfg, cErr := loadTierConfig(q, code, at)
		if cErr != nil {
			return domain.PlanTierConfig{}, false, false, cErr
		}
		if cfg.DailyTargetLimit > effective.DailyTargetLimit {
			effective.DailyTargetLimit = cfg.DailyTargetLimit
		}
		if cfg.DailyScheduledRuns > effective.DailyScheduledRuns {
			effective.DailyScheduledRuns = cfg.DailyScheduledRuns
		}
		if cfg.MaxDouyinAccounts > effective.MaxDouyinAccounts {
			effective.MaxDouyinAccounts = cfg.MaxDouyinAccounts
		}
		if cfg.QueuePriority > effective.QueuePriority {
			effective.QueuePriority = cfg.QueuePriority
		}
		if cfg.QueuePriority > bestPriority || (cfg.QueuePriority == bestPriority && cfg.TierCode < bestNameCode) {
			bestPriority = cfg.QueuePriority
			bestNameCode = cfg.TierCode
			effective.TierCode = cfg.TierCode
			effective.DisplayName = cfg.DisplayName
			effective.IsDefault = cfg.IsDefault
			effective.Enabled = cfg.Enabled
			effective.SortOrder = cfg.SortOrder
			effective.UpdatedAt = cfg.UpdatedAt
		}
	}
	return effective, false, longTerm, nil
}

func tierExistsAndEnabled(tx *sql.Tx, tierCode string) error {
	var isDefault, enabled int
	err := tx.QueryRow(`SELECT is_default,enabled FROM plan_tier_configs WHERE tier_code=?`, tierCode).Scan(&isDefault, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return application.ErrInvalidPackage
	}
	if err != nil {
		return err
	}
	if isDefault == 1 || enabled != 1 {
		return application.ErrInvalidPackage
	}
	return nil
}

func (r Repository) ListPlanTiers() ([]domain.PlanTierConfig, error) {
	return listAllTierConfigs(r.DB, true, time.Now().UTC())
}

func (r Repository) ListAdminPlanTiers(adminID string) ([]domain.PlanTierConfig, error) {
	if err := requireAdminDB(r.DB, adminID); err != nil {
		return nil, err
	}
	return listAdminTierConfigsWithUsage(r.DB, time.Now().UTC())
}

func validateTierNumbers(dailyTargetLimit, dailyScheduledRuns, maxDouyinAccounts, queuePriority int) bool {
	return dailyTargetLimit >= 0 && dailyTargetLimit <= 10000 &&
		dailyScheduledRuns >= 1 && dailyScheduledRuns <= 10 &&
		maxDouyinAccounts >= 1 && maxDouyinAccounts <= 50 &&
		queuePriority >= 0 && queuePriority <= 100
}

func (r Repository) CreatePlanTier(adminID string, input domain.PlanTierCreate, now time.Time) (domain.PlanTierConfig, error) {
	name := strings.TrimSpace(input.DisplayName)
	if name == "" || len([]rune(name)) > 40 || !validateTierNumbers(input.DailyTargetLimit, input.DailyScheduledRuns, input.MaxDouyinAccounts, input.QueuePriority) {
		return domain.PlanTierConfig{}, application.ErrInvalidPackage
	}
	code := strings.TrimSpace(strings.ToLower(input.TierCode))
	if code == "" {
		randID, err := randomID()
		if err != nil {
			return domain.PlanTierConfig{}, err
		}
		code = "tier_" + randID[:8]
	} else {
		var ok bool
		code, ok = domain.NormalizePaidTier(code)
		if !ok {
			return domain.PlanTierConfig{}, application.ErrInvalidPackage
		}
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.PlanTierConfig{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.PlanTierConfig{}, err
	}
	sortOrder := input.SortOrder
	if sortOrder <= 0 {
		if err = tx.QueryRow(`SELECT COALESCE(MAX(sort_order),0)+10 FROM plan_tier_configs`).Scan(&sortOrder); err != nil {
			return domain.PlanTierConfig{}, err
		}
	}
	ms := now.UTC().UnixMilli()
	if _, err = tx.Exec(`INSERT INTO plan_tier_configs(tier_code,display_name,daily_target_limit,daily_scheduled_runs,max_douyin_accounts,queue_priority,is_default,enabled,sort_order,updated_at,updated_by)
	  VALUES(?,?,?,?,?,?,0,1,?,?,?)`,
		code, name, input.DailyTargetLimit, input.DailyScheduledRuns, input.MaxDouyinAccounts, input.QueuePriority, sortOrder, ms, adminID); err != nil {
		if isUnique(err) {
			return domain.PlanTierConfig{}, fmt.Errorf("%w: 档位编码已存在", application.ErrInvalidPackage)
		}
		return domain.PlanTierConfig{}, err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at)
	  VALUES(?,'create_plan_tier',json_object('tier_code',?,'display_name',?,'daily_target_limit',?,'daily_scheduled_runs',?,'max_douyin_accounts',?,'queue_priority',?),?)`,
		adminID, code, name, input.DailyTargetLimit, input.DailyScheduledRuns, input.MaxDouyinAccounts, input.QueuePriority, ms); err != nil {
		return domain.PlanTierConfig{}, err
	}
	cfg, err := loadTierConfig(tx, code, now)
	if err != nil {
		return domain.PlanTierConfig{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.PlanTierConfig{}, err
	}
	return cfg, nil
}

func promoteDueScheduledTier(tx *sql.Tx, tierCode string, ms int64) error {
	var dName string
	var dLimit, dRuns, dAcc, dPrio, dEnabled, dSort, dCreated int64
	err := tx.QueryRow(`SELECT display_name,daily_target_limit,daily_scheduled_runs,max_douyin_accounts,queue_priority,enabled,sort_order,created_at
	  FROM plan_tier_scheduled_changes WHERE tier_code=? AND effective_at<=?`, tierCode, ms).
		Scan(&dName, &dLimit, &dRuns, &dAcc, &dPrio, &dEnabled, &dSort, &dCreated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE plan_tier_configs
	  SET display_name=?,daily_target_limit=?,daily_scheduled_runs=?,max_douyin_accounts=?,queue_priority=?,enabled=?,sort_order=?,updated_at=?
	  WHERE tier_code=?`, dName, dLimit, dRuns, dAcc, dPrio, dEnabled, dSort, dCreated, tierCode); err != nil {
		return err
	}
	_, err = tx.Exec(`DELETE FROM plan_tier_scheduled_changes WHERE tier_code=?`, tierCode)
	return err
}

func (r Repository) UpdatePlanTier(adminID, tierCode string, input domain.PlanTierUpdate, now time.Time) (domain.PlanTierConfig, error) {
	if !domain.IsValidTierConfigCode(tierCode) || !validateTierNumbers(input.DailyTargetLimit, input.DailyScheduledRuns, input.MaxDouyinAccounts, input.QueuePriority) {
		return domain.PlanTierConfig{}, application.ErrInvalidPackage
	}
	mode := input.EffectiveMode
	if mode == "" {
		mode = "next_day"
	}
	if mode != "next_day" && mode != "immediate" {
		return domain.PlanTierConfig{}, application.ErrInvalidPackage
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.PlanTierConfig{}, err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return domain.PlanTierConfig{}, err
	}
	ms := now.UTC().UnixMilli()
	if err = promoteDueScheduledTier(tx, tierCode, ms); err != nil {
		return domain.PlanTierConfig{}, err
	}
	current, err := loadTierConfig(tx, tierCode, now)
	if err != nil {
		return domain.PlanTierConfig{}, err
	}
	var exists int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM plan_tier_configs WHERE tier_code=?`, tierCode).Scan(&exists); err != nil {
		return domain.PlanTierConfig{}, err
	}
	if exists != 1 {
		return domain.PlanTierConfig{}, application.ErrInvalidPackage
	}
	name := strings.TrimSpace(input.DisplayName)
	if name == "" {
		name = current.DisplayName
	}
	if len([]rune(name)) > 40 {
		return domain.PlanTierConfig{}, application.ErrInvalidPackage
	}
	enabled := current.Enabled
	if input.Enabled != nil {
		if current.IsDefault && !*input.Enabled {
			return domain.PlanTierConfig{}, fmt.Errorf("%w: 默认免费版不可停用，可将每日条数设为 0", application.ErrInvalidPackage)
		}
		enabled = *input.Enabled
	}
	sortOrder := current.SortOrder
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	enabledInt := 0
	if enabled {
		enabledInt = 1
	}
	if mode == "immediate" {
		if _, err = tx.Exec(`UPDATE plan_tier_configs
		  SET display_name=?,daily_target_limit=?,daily_scheduled_runs=?,max_douyin_accounts=?,queue_priority=?,enabled=?,sort_order=?,updated_at=?,updated_by=?
		  WHERE tier_code=?`,
			name, input.DailyTargetLimit, input.DailyScheduledRuns, input.MaxDouyinAccounts, input.QueuePriority, enabledInt, sortOrder, ms, adminID, tierCode); err != nil {
			return domain.PlanTierConfig{}, err
		}
		if _, err = tx.Exec(`DELETE FROM plan_tier_scheduled_changes WHERE tier_code=?`, tierCode); err != nil {
			return domain.PlanTierConfig{}, err
		}
		if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at)
		  VALUES(?,'update_plan_tier',json_object('tier_code',?,'display_name',?,'daily_target_limit',?,'daily_scheduled_runs',?,'max_douyin_accounts',?,'queue_priority',?,'enabled',?,'effective_mode','immediate'),?)`,
			adminID, tierCode, name, input.DailyTargetLimit, input.DailyScheduledRuns, input.MaxDouyinAccounts, input.QueuePriority, enabled, ms); err != nil {
			return domain.PlanTierConfig{}, err
		}
	} else {
		effectiveAt := nextShanghaiMidnight(now)
		effMS := effectiveAt.UnixMilli()
		if _, err = tx.Exec(`INSERT INTO plan_tier_scheduled_changes(tier_code,display_name,daily_target_limit,daily_scheduled_runs,max_douyin_accounts,queue_priority,enabled,sort_order,effective_at,updated_by,created_at)
		  VALUES(?,?,?,?,?,?,?,?,?,?,?)
		  ON CONFLICT(tier_code) DO UPDATE SET
		    display_name=excluded.display_name,
		    daily_target_limit=excluded.daily_target_limit,
		    daily_scheduled_runs=excluded.daily_scheduled_runs,
		    max_douyin_accounts=excluded.max_douyin_accounts,
		    queue_priority=excluded.queue_priority,
		    enabled=excluded.enabled,
		    sort_order=excluded.sort_order,
		    effective_at=excluded.effective_at,
		    updated_by=excluded.updated_by,
		    created_at=excluded.created_at`,
			tierCode, name, input.DailyTargetLimit, input.DailyScheduledRuns, input.MaxDouyinAccounts, input.QueuePriority, enabledInt, sortOrder, effMS, adminID, ms); err != nil {
			return domain.PlanTierConfig{}, err
		}
		if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at)
		  VALUES(?,'schedule_plan_tier',json_object('tier_code',?,'display_name',?,'daily_target_limit',?,'daily_scheduled_runs',?,'max_douyin_accounts',?,'queue_priority',?,'enabled',?,'effective_mode','next_day','effective_at',?),?)`,
			adminID, tierCode, name, input.DailyTargetLimit, input.DailyScheduledRuns, input.MaxDouyinAccounts, input.QueuePriority, enabled, effMS, ms); err != nil {
			return domain.PlanTierConfig{}, err
		}
	}
	updated, err := loadTierConfig(tx, tierCode, now)
	if err != nil {
		return domain.PlanTierConfig{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.PlanTierConfig{}, err
	}
	return updated, nil
}

func (r Repository) DeletePlanTier(adminID, tierCode string, now time.Time) error {
	if !domain.IsValidTierConfigCode(tierCode) {
		return application.ErrInvalidPackage
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireAdmin(tx, adminID); err != nil {
		return err
	}
	var isDefault int
	if err = tx.QueryRow(`SELECT is_default FROM plan_tier_configs WHERE tier_code=?`, tierCode).Scan(&isDefault); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return application.ErrInvalidPackage
		}
		return err
	}
	if isDefault == 1 {
		return fmt.Errorf("%w: 默认免费版不可删除", application.ErrInvalidPackage)
	}
	var refs int
	if err = tx.QueryRow(`SELECT
	  (SELECT COUNT(*) FROM package_entitlements WHERE tier_code=?)
	  + (SELECT COUNT(*) FROM package_offers WHERE tier_code=?)
	  + (SELECT COUNT(*) FROM package_redemption_codes WHERE tier_code=?)
	  + (SELECT COUNT(*) FROM long_term_authorizations WHERE tier_code=?)`,
		tierCode, tierCode, tierCode, tierCode).Scan(&refs); err != nil {
		return err
	}
	if refs > 0 {
		return application.ErrTierInUse
	}
	if _, err = tx.Exec(`DELETE FROM plan_tier_scheduled_changes WHERE tier_code=?`, tierCode); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM plan_tier_configs WHERE tier_code=?`, tierCode); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at)
	  VALUES(?,'delete_plan_tier',json_object('tier_code',?),?)`, adminID, tierCode, now.UTC().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}
