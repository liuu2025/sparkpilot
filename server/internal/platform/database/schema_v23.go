package database

var schemaV23 = []string{
	`CREATE TABLE plan_tier_configs (
      tier_code TEXT PRIMARY KEY,
      display_name TEXT NOT NULL,
      daily_target_limit INTEGER NOT NULL CHECK(daily_target_limit >= 0 AND daily_target_limit <= 10000),
      daily_scheduled_runs INTEGER NOT NULL CHECK(daily_scheduled_runs >= 1 AND daily_scheduled_runs <= 10),
      max_douyin_accounts INTEGER NOT NULL CHECK(max_douyin_accounts >= 1 AND max_douyin_accounts <= 50),
      queue_priority INTEGER NOT NULL CHECK(queue_priority >= 0 AND queue_priority <= 100),
      is_default INTEGER NOT NULL DEFAULT 0 CHECK(is_default IN (0,1)),
      enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
      sort_order INTEGER NOT NULL DEFAULT 0,
      updated_at INTEGER NOT NULL DEFAULT (unixepoch('subsec') * 1000),
      updated_by TEXT
    )`,
	`CREATE TABLE plan_tier_scheduled_changes (
      tier_code TEXT PRIMARY KEY,
      display_name TEXT NOT NULL,
      daily_target_limit INTEGER NOT NULL CHECK(daily_target_limit >= 0 AND daily_target_limit <= 10000),
      daily_scheduled_runs INTEGER NOT NULL CHECK(daily_scheduled_runs >= 1 AND daily_scheduled_runs <= 10),
      max_douyin_accounts INTEGER NOT NULL CHECK(max_douyin_accounts >= 1 AND max_douyin_accounts <= 50),
      queue_priority INTEGER NOT NULL CHECK(queue_priority >= 0 AND queue_priority <= 100),
      enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
      sort_order INTEGER NOT NULL DEFAULT 0,
      effective_at INTEGER NOT NULL,
      updated_by TEXT,
      created_at INTEGER NOT NULL
    )`,
	`INSERT INTO plan_tier_configs(tier_code,display_name,daily_target_limit,daily_scheduled_runs,max_douyin_accounts,queue_priority,is_default,enabled,sort_order)
      VALUES
        ('free','免费版',5,1,1,10,1,1,0),
        ('member','会员',COALESCE((SELECT daily_limit FROM daily_quota_settings WHERE effective_at <= unixepoch('subsec') * 1000 ORDER BY effective_at DESC, id DESC LIMIT 1),30),2,2,50,0,1,10)`,
	`ALTER TABLE package_entitlements ADD COLUMN tier_code TEXT NOT NULL DEFAULT 'member'`,
	`ALTER TABLE package_offers ADD COLUMN tier_code TEXT NOT NULL DEFAULT 'member'`,
	`ALTER TABLE package_redemption_codes ADD COLUMN tier_code TEXT NOT NULL DEFAULT 'member'`,
	`ALTER TABLE long_term_authorizations ADD COLUMN tier_code TEXT NOT NULL DEFAULT 'member'`,
	`CREATE INDEX IF NOT EXISTS package_entitlements_owner_tier_window_idx
      ON package_entitlements(owner_user_id, tier_code, starts_at, expires_at) WHERE terminated_at IS NULL`,
}
