package sqlite

import (
	"database/sql"
	"encoding/json"
	"sparkpilot/server/internal/modules/sendtask/domain"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"sparkpilot/server/internal/platform/database"
	"sync"
	"testing"
	"time"
)

func quotaTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := t.TempDir() + "/app.sqlite"
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('owner','100001','user','s','h'),('admin','100000','admin','s','h');
	 INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state) VALUES('dy','owner','123','test',1,'{}');
	 DELETE FROM daily_quota_settings;
	 INSERT INTO daily_quota_settings(daily_limit,effective_at,created_at) VALUES(2,0,0);
	 UPDATE plan_tier_configs SET daily_target_limit=2 WHERE tier_code='free';
	 INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES('owner',1,10,0)`)
	if err != nil {
		t.Fatal(err)
	}
	return db, path
}

func reservedTestRun(t *testing.T, db *sql.DB, id string, at time.Time) domain.Run {
	t.Helper()
	run := domain.Run{ID: id, OwnerID: "owner", DouyinUID: "dy", Mode: "send", Source: "test", Status: domain.RunFastScan, CreatedAt: at, SnapshotTargetCount: 6, SelectedTargetCount: 6}
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		run.Targets = append(run.Targets, domain.Target{ConversationID: id, Status: domain.TargetPending, UpdatedAt: at})
	}
	if err := (RunRepository{DB: db}).Save(run); err != nil {
		t.Fatal(err)
	}
	allowance, err := (subscriptionsqlite.Repository{DB: db}).ReserveDailyTargets("owner", "dy", id, 6, at)
	if err != nil || allowance.FreeUsed != 2 || allowance.PermanentUsed != 4 {
		t.Fatalf("allowance=%+v err=%v", allowance, err)
	}
	if safe, err := (RunRepository{DB: db}).CanRestart(id); err != nil || safe {
		t.Fatalf("reserved run may restart: safe=%v err=%v", safe, err)
	}
	return run
}

func recordOutcome(t *testing.T, db *sql.DB, runID, id, outcome string) {
	t.Helper()
	quota := subscriptionsqlite.Repository{DB: db}
	if err := quota.BeginTargetSend(runID, id, time.Now()); err != nil {
		t.Fatal(err)
	}
	if outcome != "sending" {
		if err := quota.FinishTargetSend(runID, id, outcome, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

func assertSettlement(t *testing.T, db *sql.DB, id string, charged, freeRefund, permanentRefund int) {
	t.Helper()
	var gotCharge, gotFree, gotPermanent int
	if err := db.QueryRow(`SELECT charged_count,free_refunded,permanent_refunded FROM quota_settlements WHERE run_id=?`, id).Scan(&gotCharge, &gotFree, &gotPermanent); err != nil {
		t.Fatal(err)
	}
	if gotCharge != charged || gotFree != freeRefund || gotPermanent != permanentRefund {
		t.Fatalf("settlement=(%d,%d,%d) want=(%d,%d,%d)", gotCharge, gotFree, gotPermanent, charged, freeRefund, permanentRefund)
	}
	var balance, used, refundEntries int
	if err := db.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id='owner' AND owner_lifecycle_no=1`).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COALESCE(SUM(selected_count),0) FROM platform_daily_target_usage WHERE owner_user_id='owner' AND owner_lifecycle_no=1`).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if balance != 6+permanentRefund || used != 2-freeRefund {
		t.Fatalf("wallet=%d used=%d", balance, used)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM permanent_quota_ledger WHERE run_id=? AND delta>0`, id).Scan(&refundEntries); err != nil {
		t.Fatal(err)
	}
	if (permanentRefund > 0 && refundEntries != 1) || (permanentRefund == 0 && refundEntries != 0) {
		t.Fatalf("refund entries=%d", refundEntries)
	}
}

func TestQuotaSettlementResultsAndReplay(t *testing.T) {
	for _, tc := range []struct {
		name                                 string
		outcomes                             []string
		charged, freeRefund, permanentRefund int
	}{
		{"all_success", []string{"sent", "sent", "sent", "sent", "sent", "sent"}, 6, 0, 0},
		{"failed_and_unexecuted", []string{"not_sent"}, 0, 2, 4},
		{"free_first", []string{"sent"}, 1, 1, 4},
		{"unknown_is_charged", []string{"sent", "unknown", "not_sent"}, 2, 0, 4},
		{"interrupted_send_is_charged", []string{"sent", "sending", "unknown", "not_sent"}, 3, 0, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, _ := quotaTestDB(t)
			run := reservedTestRun(t, db, "run", time.Now())
			for i, outcome := range tc.outcomes {
				recordOutcome(t, db, run.ID, run.Targets[i].ConversationID, outcome)
			}
			if len(tc.outcomes) > 0 {
				if err := (subscriptionsqlite.Repository{DB: db}).BeginTargetSend(run.ID, "a", time.Now()); err == nil {
					t.Fatal("duplicate send intent accepted")
				}
			}
			if len(tc.outcomes) == 6 {
				if err := (subscriptionsqlite.Repository{DB: db}).BeginTargetSend(run.ID, "overflow", time.Now()); err == nil {
					t.Fatal("send exceeded reservation")
				}
			}
			run.Status = domain.RunAborted
			repo := RunRepository{DB: db}
			if err := repo.Save(run); err != nil {
				t.Fatal(err)
			}
			// Concurrent retries and late nonterminal events cannot refund twice.
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() {
					if err := repo.Save(run); err != nil {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			stale := run
			stale.Status = domain.RunFastScan
			if err := repo.Save(stale); err != nil {
				t.Fatal(err)
			}
			assertSettlement(t, db, run.ID, tc.charged, tc.freeRefund, tc.permanentRefund)
			if err := (subscriptionsqlite.Repository{DB: db}).BeginTargetSend(run.ID, "late", time.Now()); err == nil {
				t.Fatal("settled run resumed sending")
			}
			var status string
			if err := db.QueryRow(`SELECT status FROM automation_runs WHERE id=?`, run.ID).Scan(&status); err != nil || status != "aborted" {
				t.Fatalf("status=%s err=%v", status, err)
			}
		})
	}
}

func TestQuotaSettlementRollbackIsAtomic(t *testing.T) {
	db, _ := quotaTestDB(t)
	run := reservedTestRun(t, db, "rollback", time.Now())
	run.Status = domain.RunCompletedWithErrors
	if _, err := db.Exec(`CREATE TRIGGER reject_settlement BEFORE INSERT ON quota_settlements BEGIN SELECT RAISE(ABORT,'simulated storage failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := (RunRepository{DB: db}).Save(run); err == nil {
		t.Fatal("expected settlement failure")
	}
	var balance, used, refunds int
	if err := db.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id='owner'`).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT selected_count FROM platform_daily_target_usage WHERE owner_user_id='owner'`).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM permanent_quota_ledger WHERE delta>0`).Scan(&refunds); err != nil {
		t.Fatal(err)
	}
	if balance != 6 || used != 2 || refunds != 0 {
		t.Fatalf("partial rollback: balance=%d used=%d refunds=%d", balance, used, refunds)
	}
	if _, err := db.Exec(`DROP TRIGGER reject_settlement`); err != nil {
		t.Fatal(err)
	}
	if err := (RunRepository{DB: db}).Save(run); err != nil {
		t.Fatal(err)
	}
	assertSettlement(t, db, run.ID, 0, 2, 4)
}

func TestRestartRecoversJournalWithoutDeliveredProgress(t *testing.T) {
	for _, snapshotLost := range []bool{false, true} {
		t.Run(map[bool]string{false: "stale_snapshot", true: "snapshot_lost"}[snapshotLost], func(t *testing.T) {
			db, path := quotaTestDB(t)
			run := reservedTestRun(t, db, "crash", time.Now())
			recordOutcome(t, db, run.ID, "a", "sent")
			recordOutcome(t, db, run.ID, "b", "unknown")
			recordOutcome(t, db, run.ID, "c", "sending")
			recordOutcome(t, db, run.ID, "d", "not_sent")
			if snapshotLost {
				run.Targets = nil
				run.SnapshotTargetCount = 0
				run.SelectedTargetCount = 0
				if err := (RunRepository{DB: db}).Save(run); err != nil {
					t.Fatal(err)
				}
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := database.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			repo := RunRepository{DB: reopened}
			if err = repo.RecoverInterrupted(time.Now()); err != nil {
				t.Fatal(err)
			}
			if err = repo.RecoverInterrupted(time.Now()); err != nil {
				t.Fatal(err)
			}
			assertSettlement(t, reopened, run.ID, 3, 0, 3)
			var payload []byte
			if err = reopened.QueryRow(`SELECT payload_json FROM automation_runs WHERE id=?`, run.ID).Scan(&payload); err != nil {
				t.Fatal(err)
			}
			var recovered domain.Run
			if err = json.Unmarshal(payload, &recovered); err != nil {
				t.Fatal(err)
			}
			if recovered.VerifiedCount != 1 || recovered.UnknownCount != 2 || recovered.PendingCount != 0 || recovered.SelectedTargetCount != 6 {
				t.Fatalf("recovered=%+v", recovered)
			}
		})
	}
}

func TestQuotaRefundUsesOriginalDayAndLifecycle(t *testing.T) {
	db, _ := quotaTestDB(t)
	beforeMidnight := time.Date(2026, 10, 21, 15, 59, 0, 0, time.UTC)
	run := reservedTestRun(t, db, "old-day", beforeMidnight)
	_, err := db.Exec(`INSERT INTO platform_daily_target_usage(owner_user_id,owner_lifecycle_no,local_date,selected_count,updated_at) VALUES('owner',1,'2026-10-22',1,0);
	 INSERT INTO platform_account_lifecycles(user_id,lifecycle_no,started_at) VALUES('owner',2,1);
	 UPDATE platform_users SET account_lifecycle_no=2 WHERE id='owner';
	 INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES('owner',2,100,1);
	 UPDATE douyin_accounts SET owner_user_id='admin' WHERE uid='dy'`)
	if err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunAborted
	if err = (RunRepository{DB: db}).Save(run); err != nil {
		t.Fatal(err)
	}
	var oldDay, newDay, oldWallet, newWallet int
	if err = db.QueryRow(`SELECT selected_count FROM platform_daily_target_usage WHERE local_date='2026-10-21'`).Scan(&oldDay); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT selected_count FROM platform_daily_target_usage WHERE local_date='2026-10-22'`).Scan(&newDay); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id='owner' AND owner_lifecycle_no=1`).Scan(&oldWallet); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id='owner' AND owner_lifecycle_no=2`).Scan(&newWallet); err != nil {
		t.Fatal(err)
	}
	if oldDay != 0 || newDay != 1 || oldWallet != 10 || newWallet != 100 {
		t.Fatalf("days=%d/%d wallets=%d/%d", oldDay, newDay, oldWallet, newWallet)
	}
}

func TestLegacyQuotaRefundAndOldPolicyReservations(t *testing.T) {
	for _, oldPolicy := range []bool{false, true} {
		t.Run(map[bool]string{false: "refundable", true: "historical"}[oldPolicy], func(t *testing.T) {
			db, _ := quotaTestDB(t)
			if _, err := db.Exec(`DELETE FROM daily_quota_settings`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO package_entitlements(owner_user_id,source,tier_code,validity_type,duration_days,starts_at,expires_at,created_at)
			  VALUES('owner','admin_grant','member','duration',30,0,4102444800000,0)`); err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			run := domain.Run{ID: "legacy", OwnerID: "owner", DouyinUID: "dy", Mode: "send", Source: "test", Status: domain.RunCreated, CreatedAt: now}
			repo := RunRepository{DB: db}
			quota := subscriptionsqlite.Repository{DB: db}
			if err := repo.Save(run); err != nil {
				t.Fatal(err)
			}
			if _, err := quota.ReserveDailyTargets("owner", "dy", run.ID, 6, now); err != nil {
				t.Fatal(err)
			}
			if oldPolicy {
				if _, err := db.Exec(`UPDATE quota_reservations SET settlement_version=0 WHERE run_id='legacy'`); err != nil {
					t.Fatal(err)
				}
			} else {
				recordOutcome(t, db, run.ID, "a", "sent")
			}
			run.Status = domain.RunAborted
			if err := repo.Save(run); err != nil {
				t.Fatal(err)
			}
			used, _, _, err := quota.DailyTargetUsage("owner", "dy", now)
			want := 1
			if oldPolicy {
				want = 6
			}
			if err != nil || used != want {
				t.Fatalf("used=%d want=%d err=%v", used, want, err)
			}
		})
	}
}
