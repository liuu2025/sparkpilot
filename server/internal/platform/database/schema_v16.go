package database

// Version 16 introduces account-wide sending credits, individual long-term
// authorization, bulk package grants, and administrator-managed contact cards.
var schemaV16 = []string{
	`CREATE TABLE daily_quota_settings (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      daily_limit INTEGER NOT NULL CHECK(daily_limit BETWEEN 0 AND 100000),
      effective_at INTEGER NOT NULL,
      created_by TEXT REFERENCES platform_users(id),
      created_at INTEGER NOT NULL
    )`,
	`CREATE INDEX daily_quota_settings_effective_idx ON daily_quota_settings(effective_at DESC,id DESC)`,
	`INSERT INTO daily_quota_settings(daily_limit,effective_at,created_at)
      VALUES(10,CAST(strftime('%s','now','+8 hours','start of day','+1 day','-8 hours') AS INTEGER)*1000,unixepoch('subsec')*1000)`,
	`CREATE TABLE platform_daily_target_usage (
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      owner_lifecycle_no INTEGER NOT NULL CHECK(owner_lifecycle_no>=1),
      local_date TEXT NOT NULL,
      selected_count INTEGER NOT NULL DEFAULT 0 CHECK(selected_count>=0),
      updated_at INTEGER NOT NULL,
      PRIMARY KEY(owner_user_id,owner_lifecycle_no,local_date)
    )`,
	`CREATE TABLE permanent_quota_wallets (
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      owner_lifecycle_no INTEGER NOT NULL CHECK(owner_lifecycle_no>=1),
      balance INTEGER NOT NULL DEFAULT 0 CHECK(balance>=0),
      updated_at INTEGER NOT NULL,
      PRIMARY KEY(owner_user_id,owner_lifecycle_no)
    )`,
	`CREATE TABLE quota_reservations (
      run_id TEXT PRIMARY KEY REFERENCES automation_runs(id) ON DELETE CASCADE,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      owner_lifecycle_no INTEGER NOT NULL CHECK(owner_lifecycle_no>=1),
      douyin_uid TEXT NOT NULL,
      local_date TEXT NOT NULL,
      requested_count INTEGER NOT NULL CHECK(requested_count>=0),
      selected_count INTEGER NOT NULL CHECK(selected_count>=0),
      free_used INTEGER NOT NULL CHECK(free_used>=0),
      permanent_used INTEGER NOT NULL CHECK(permanent_used>=0),
      daily_limit INTEGER NOT NULL CHECK(daily_limit>=0),
      daily_used_before INTEGER NOT NULL CHECK(daily_used_before>=0),
      daily_used_after INTEGER NOT NULL CHECK(daily_used_after>=0),
      created_at INTEGER NOT NULL
    )`,
	`CREATE INDEX quota_reservations_owner_date_idx ON quota_reservations(owner_user_id,owner_lifecycle_no,local_date,created_at DESC)`,
	`CREATE TABLE permanent_quota_ledger (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      owner_lifecycle_no INTEGER NOT NULL CHECK(owner_lifecycle_no>=1),
      change_type TEXT NOT NULL CHECK(change_type IN ('admin_grant','code_redemption','run_reservation')),
      delta INTEGER NOT NULL CHECK(delta<>0),
      balance_before INTEGER NOT NULL CHECK(balance_before>=0),
      balance_after INTEGER NOT NULL CHECK(balance_after>=0),
      run_id TEXT REFERENCES automation_runs(id) ON DELETE SET NULL,
      douyin_uid TEXT,
      admin_user_id TEXT REFERENCES platform_users(id),
      note TEXT NOT NULL DEFAULT '',
      created_at INTEGER NOT NULL
    )`,
	`CREATE INDEX permanent_quota_ledger_owner_idx ON permanent_quota_ledger(owner_user_id,owner_lifecycle_no,created_at DESC,id DESC)`,
	`CREATE TABLE long_term_authorizations (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      owner_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      owner_lifecycle_no INTEGER NOT NULL CHECK(owner_lifecycle_no>=1),
      granted_by TEXT NOT NULL REFERENCES platform_users(id),
      granted_at INTEGER NOT NULL,
      note TEXT NOT NULL DEFAULT '',
      revoked_by TEXT REFERENCES platform_users(id),
      revoked_at INTEGER,
      revocation_reason TEXT NOT NULL DEFAULT '',
      CHECK((revoked_at IS NULL AND revoked_by IS NULL) OR (revoked_at IS NOT NULL AND revoked_by IS NOT NULL))
    )`,
	`CREATE UNIQUE INDEX long_term_authorizations_active_idx ON long_term_authorizations(owner_user_id,owner_lifecycle_no) WHERE revoked_at IS NULL`,
	`CREATE TABLE package_grant_batches (
      id TEXT PRIMARY KEY,
      validity_type TEXT NOT NULL CHECK(validity_type IN ('duration','fixed_date')),
      duration_days INTEGER,
      fixed_expires_at INTEGER,
      recipient_count INTEGER NOT NULL CHECK(recipient_count>=0),
      success_count INTEGER NOT NULL DEFAULT 0 CHECK(success_count>=0),
      created_by TEXT NOT NULL REFERENCES platform_users(id),
      created_at INTEGER NOT NULL
    )`,
	`ALTER TABLE package_entitlements ADD COLUMN grant_batch_id TEXT REFERENCES package_grant_batches(id)`,
	`CREATE UNIQUE INDEX package_entitlements_batch_owner_idx ON package_entitlements(grant_batch_id,owner_user_id) WHERE grant_batch_id IS NOT NULL`,
	`CREATE TABLE support_contacts (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      kind TEXT NOT NULL CHECK(kind IN ('qq_group','wechat_group','official_account','other')),
      title TEXT NOT NULL,
      summary TEXT NOT NULL DEFAULT '',
      description TEXT NOT NULL DEFAULT '',
      image_data BLOB,
      image_mime TEXT NOT NULL DEFAULT '',
      visible INTEGER NOT NULL DEFAULT 1 CHECK(visible IN (0,1)),
      sort_order INTEGER NOT NULL,
      created_by TEXT REFERENCES platform_users(id),
      updated_by TEXT REFERENCES platform_users(id),
      created_at INTEGER NOT NULL,
      updated_at INTEGER NOT NULL
    )`,
	`CREATE TABLE support_contact_fields (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      contact_id INTEGER NOT NULL REFERENCES support_contacts(id) ON DELETE CASCADE,
      label TEXT NOT NULL,
      value TEXT NOT NULL,
      button_label TEXT NOT NULL DEFAULT '复制',
      sort_order INTEGER NOT NULL
    )`,
	`CREATE INDEX support_contacts_order_idx ON support_contacts(sort_order,id)`,
}
