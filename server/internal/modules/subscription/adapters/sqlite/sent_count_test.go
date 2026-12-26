package sqlite

import (
	"encoding/json"
	"errors"
	"sparkpilot/server/internal/modules/subscription/application"
	"testing"
	"time"
)

func insertSentCountRun(t *testing.T, repository Repository, id, owner, uid, mode, source, status string, verified int, at time.Time) {
	t.Helper()
	payload, err := json.Marshal(map[string]int{"verified_count": verified, "failed_count": 3, "unknown_count": 2, "selected_target_count": 12})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repository.DB.Exec(`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at)
	  VALUES(?,?,?,?,?,?,?,?)`, id, owner, uid, mode, source, status, string(payload), at.UnixMilli()); err != nil {
		t.Fatal(err)
	}
}

func TestDailyDouyinSentCountIsIndependentOfQuota(t *testing.T) {
	for _, modern := range []bool{false, true} {
		for _, admin := range []bool{false, true} {
			name := map[bool]string{false: "legacy", true: "shared"}[modern] + "/" + map[bool]string{false: "user", true: "admin"}[admin]
			t.Run(name, func(t *testing.T) {
				repository := testRepository(t)
				if _, err := repository.DB.Exec(`INSERT INTO package_entitlements(owner_user_id,source,tier_code,validity_type,duration_days,starts_at,expires_at,created_at)
				  VALUES('user','admin_grant','member','duration',30,0,4102444800000,0)`); err != nil {
					t.Fatal(err)
				}
				// The Beijing day starts on the preceding UTC date.
				start := time.Date(2026, 10, 21, 0, 0, 0, 0, shanghai)
				now := start.Add(12 * time.Hour).UTC()
				if _, err := repository.DB.Exec(`DELETE FROM daily_quota_settings`); err != nil {
					t.Fatal(err)
				}
				if modern {
					if _, err := repository.DB.Exec(`INSERT INTO daily_quota_settings(daily_limit,effective_at,created_at) VALUES(20,?,?)`, start.Add(-time.Hour).UnixMilli(), start.Add(-time.Hour).UnixMilli()); err != nil {
						t.Fatal(err)
					}
				}
				owner, uid := "user", "a"
				if admin {
					owner, uid = "admin", "root"
					if _, err := repository.DB.Exec(`INSERT INTO package_entitlements(owner_user_id,source,tier_code,validity_type,duration_days,starts_at,expires_at,created_at)
					  VALUES('admin','admin_grant','member','duration',30,?,?,?)`, start.Add(-time.Hour).UnixMilli(), start.AddDate(0, 0, 30).UnixMilli(), start.Add(-time.Hour).UnixMilli()); err != nil {
						t.Fatal(err)
					}
				}
				for _, item := range []struct {
					id, mode, source, status string
					verified                 int
					at                       time.Time
				}{
					{"main", "send", "scheduled", "completed_with_errors", 7, now},
					{"start", "send", "test", "aborted", 2, start},
					{"end", "send", "scheduled", "fast_scan", 1, start.AddDate(0, 0, 1).Add(-time.Millisecond)},
					{"yesterday", "send", "scheduled", "completed", 100, start.Add(-time.Millisecond)},
					{"tomorrow", "send", "scheduled", "completed", 100, start.AddDate(0, 0, 1)},
					{"check", "dry_run", "dry_run", "completed", 100, now},
					{"dry-source", "send", "dry_run", "completed", 100, now},
				} {
					insertSentCountRun(t, repository, item.id, owner, uid, item.mode, item.source, item.status, item.verified, item.at)
				}
				insertSentCountRun(t, repository, "other-account", "user", "b", "send", "scheduled", "completed", 100, now)
				allowance, err := repository.ReserveDailyTargets(owner, uid, "main", 12, now)
				if err != nil || allowance.Selected != 12 || allowance.Unlimited {
					t.Fatalf("allowance=%+v err=%v", allowance, err)
				}
				sent, err := repository.DailyDouyinTargetUsage(owner, uid, now)
				if err != nil || sent != 10 {
					t.Fatalf("sent=%d want=10 err=%v", sent, err)
				}
				used, _, unlimited, err := repository.DailyTargetUsage(owner, uid, now)
				if err != nil || used != 12 || unlimited {
					t.Fatalf("quota changed: used=%d want=12 unlimited=%v err=%v", used, unlimited, err)
				}
			})
		}
	}
}

func TestDailyDouyinSentCountExcludesPreviousOwnerAndLifecycle(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 10, 21, 3, 0, 0, 0, time.UTC)
	insertSentCountRun(t, repository, "previous-owner", "user", "a", "send", "scheduled", "completed", 50, now)
	for _, statement := range []string{
		`UPDATE douyin_bindings SET ended_at=1,end_reason='transfer' WHERE douyin_uid='a' AND ended_at IS NULL`,
		`UPDATE douyin_accounts SET owner_user_id='admin',management_order=2 WHERE uid='a'`,
		`INSERT INTO douyin_bindings(douyin_uid,owner_user_id,owner_lifecycle_no,started_at) VALUES('a','admin',1,1)`,
	} {
		if _, err := repository.DB.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	insertSentCountRun(t, repository, "current-owner", "admin", "a", "send", "scheduled", "completed", 3, now)
	if sent, err := repository.DailyDouyinTargetUsage("admin", "a", now); err != nil || sent != 3 {
		t.Fatalf("transferred count=%d want=3 err=%v", sent, err)
	}
	if _, err := repository.DailyDouyinTargetUsage("user", "a", now); !errors.Is(err, application.ErrSubscriptionEnded) {
		t.Fatalf("previous owner access err=%v", err)
	}
	for _, statement := range []string{
		`UPDATE douyin_bindings SET ended_at=2,end_reason='cancelled' WHERE owner_user_id='admin' AND ended_at IS NULL`,
		`UPDATE platform_account_lifecycles SET ended_at=2,end_reason='cancelled' WHERE user_id='admin' AND lifecycle_no=1`,
		`INSERT INTO platform_account_lifecycles(user_id,lifecycle_no,started_at) VALUES('admin',2,2)`,
		`UPDATE platform_users SET account_lifecycle_no=2 WHERE id='admin'`,
		`INSERT INTO douyin_bindings(douyin_uid,owner_user_id,owner_lifecycle_no,started_at) VALUES('a','admin',2,2)`,
	} {
		if _, err := repository.DB.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	insertSentCountRun(t, repository, "new-lifecycle", "admin", "a", "send", "scheduled", "completed", 1, now)
	if sent, err := repository.DailyDouyinTargetUsage("admin", "a", now); err != nil || sent != 1 {
		t.Fatalf("new lifecycle count=%d want=1 err=%v", sent, err)
	}
}
