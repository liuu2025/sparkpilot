package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestSchemaV22UpgradesToV23WithPlanTiersAndLegacyMemberBackfill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v22.sqlite")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = raw.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err = raw.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.version >= 23 {
			continue
		}
		tx, beginErr := raw.Begin()
		if beginErr != nil {
			raw.Close()
			t.Fatal(beginErr)
		}
		for _, stmt := range m.statements {
			if _, execErr := tx.Exec(stmt); execErr != nil {
				tx.Rollback()
				raw.Close()
				t.Fatalf("apply v%d: %v", m.version, execErr)
			}
		}
		if _, execErr := tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES (?, 1700000000000)`, m.version); execErr != nil {
			tx.Rollback()
			raw.Close()
			t.Fatal(execErr)
		}
		if commitErr := tx.Commit(); commitErr != nil {
			raw.Close()
			t.Fatal(commitErr)
		}
	}

	seed := []string{
		`INSERT INTO platform_users(id,account,role,password_salt,password_hash,status,auth_method,account_lifecycle_no)
		 VALUES('u1','100001','user','salt','hash','active','external',1),('a1','100000','admin','salt','hash','active','external',1)`,
		`INSERT INTO daily_quota_settings(daily_limit,effective_at,created_by,created_at) VALUES(45,1700000000000,'a1',1700000000000)`,
		`INSERT INTO package_entitlements(owner_user_id,source,validity_type,duration_days,starts_at,expires_at,granted_by,created_at)
		 VALUES('u1','admin_grant','duration',30,1700000000000,1900000000000,'a1',1700000000000)`,
		`INSERT INTO long_term_authorizations(owner_user_id,owner_lifecycle_no,granted_by,granted_at,note)
		 VALUES('u1',1,'a1',1700000000000,'legacy')`,
	}
	for _, stmt := range seed {
		if _, err = raw.Exec(stmt); err != nil {
			raw.Close()
			t.Fatal(err)
		}
	}
	if err = raw.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var freeLimit, memberLimit, tierCount int
	if err = db.QueryRow(`SELECT daily_target_limit FROM plan_tier_configs WHERE tier_code='free'`).Scan(&freeLimit); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT daily_target_limit FROM plan_tier_configs WHERE tier_code='member'`).Scan(&memberLimit); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM plan_tier_configs`).Scan(&tierCount); err != nil {
		t.Fatal(err)
	}
	if freeLimit != 5 || memberLimit != 45 || tierCount != 2 {
		t.Fatalf("unexpected seeded tiers: free=%d member=%d count=%d", freeLimit, memberLimit, tierCount)
	}

	var entTier string
	if err = db.QueryRow(`SELECT tier_code FROM package_entitlements WHERE owner_user_id='u1'`).Scan(&entTier); err != nil {
		t.Fatal(err)
	}
	if entTier != "member" {
		t.Fatalf("expected legacy entitlement backfilled to member, got ent=%s", entTier)
	}
	var ltExists int
	if err = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='long_term_authorizations'`).Scan(&ltExists); err != nil {
		t.Fatal(err)
	}
	if ltExists != 0 {
		t.Fatalf("expected long_term_authorizations table dropped in v23")
	}
}
