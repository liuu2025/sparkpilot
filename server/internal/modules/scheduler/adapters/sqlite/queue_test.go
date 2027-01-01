package sqlite

import (
	"errors"
	"sparkpilot/server/internal/modules/scheduler/application"
	"sparkpilot/server/internal/modules/scheduler/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func openQueueTestDB(t *testing.T) QueueRepository {
	t.Helper()
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, statement := range []string{
		`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
        ('u1','1','user','s','h'),('u2','2','user','s','h'),('admin','3','admin','s','h')`,
		`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state) VALUES
        ('a1','u1','a1','a1',1,'{}'),('a2','u1','a2','a2',2,'{}'),
        ('b1','u2','b1','b1',1,'{}'),('root','admin','root','root',1,'{}')`,
		`INSERT INTO automation_settings(douyin_uid,message_text,schedule_first_minute) VALUES
        ('a1','hello',671),('a2','hello',671),('b1','hello',671),('root','hello',671)`,
		`INSERT INTO package_entitlements(owner_user_id,source,validity_type,duration_days,starts_at,expires_at,created_at) VALUES
		('u1','admin_grant','duration',30,0,4102444800000,0),('u2','admin_grant','duration',30,0,4102444800000,0)`,
	} {
		if _, err = db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	return QueueRepository{DB: db}
}

func TestQueueOrdering(t *testing.T) {
	repository := openQueueTestDB(t)
	ready := time.Date(2026, 9, 27, 11, 11, 0, 0, time.UTC).UnixMilli()
	for _, values := range [][]any{{"u2", "b1"}, {"u1", "a2"}, {"u1", "a1"}} {
		if _, err := repository.DB.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,message_text)
          VALUES(?,?,'test',?,'hello')`, values[0], values[1], ready); err != nil {
			t.Fatal(err)
		}
	}
	for index, expected := range []string{"a1", "a2", "b1"} {
		job, err := repository.ClaimNext(time.UnixMilli(ready))
		if err != nil || job.DouyinUID != expected {
			t.Fatalf("claim %d: uid=%s err=%v", index, job.DouyinUID, err)
		}
		if err = repository.Complete(job.ID, "", "", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunningJobHeartbeatIsPersisted(t *testing.T) {
	repository := openQueueTestDB(t)
	ready := time.Date(2026, 9, 28, 1, 0, 0, 0, time.UTC)
	if _, err := repository.DB.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,message_text)
      VALUES('u1','a1','test',?,'hello')`, ready.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	job, err := repository.ClaimNext(ready)
	if err != nil {
		t.Fatal(err)
	}
	heartbeat := ready.Add(7 * time.Second)
	if err = repository.Heartbeat(job.ID, heartbeat); err != nil {
		t.Fatal(err)
	}
	stored, err := repository.GetJob("u1", job.ID)
	if err != nil || stored.HeartbeatAt == nil || !stored.HeartbeatAt.Equal(heartbeat) {
		t.Fatalf("heartbeat=%v err=%v", stored.HeartbeatAt, err)
	}
	if err = repository.Complete(job.ID, "", "", heartbeat.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
}

func TestRunningJobImmediatelyExposesAttachedRunProgress(t *testing.T) {
	repository := openQueueTestDB(t)
	ready := time.Now().UTC()
	if _, err := repository.DB.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,message_text)
	  VALUES('u1','a1','test',?,'hello')`, ready.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	job, err := repository.ClaimNext(ready)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repository.DB.Exec(`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at)
	  VALUES('run','u1','a1','send','test','initializing',json_object('current_phase','initialization'),?)`, ready.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err = repository.AttachRun(job.ID, "run"); err != nil {
		t.Fatal(err)
	}
	stored, err := repository.GetJob("u1", job.ID)
	if err != nil || stored.RunID != "run" || stored.RunStatus != "initializing" || stored.RunPhase != "initialization" {
		t.Fatalf("unexpected attached run: %+v err=%v", stored, err)
	}
}

func TestListJobsIsOwnerScopedAndIncludesGlobalQueuePosition(t *testing.T) {
	repository := openQueueTestDB(t)
	ready := time.Date(2026, 9, 28, 1, 0, 0, 0, time.UTC).UnixMilli()
	for _, values := range [][]any{{"u2", "b1"}, {"u1", "a2"}, {"u1", "a1"}} {
		if _, err := repository.DB.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,message_text)
          VALUES(?,?,'test',?,'hello')`, values[0], values[1], ready); err != nil {
			t.Fatal(err)
		}
	}
	page, err := repository.ListJobs("u1", domain.JobFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Jobs) != 2 {
		t.Fatalf("total=%d jobs=%d", page.Total, len(page.Jobs))
	}
	positions := map[string]int{}
	for _, job := range page.Jobs {
		if job.OwnerID != "u1" || job.AccountNickname == "" || job.QueuePosition == nil {
			t.Fatalf("unexpected job: %+v", job)
		}
		positions[job.DouyinUID] = *job.QueuePosition
	}
	if positions["a1"] != 1 || positions["a2"] != 2 {
		t.Fatalf("positions=%v", positions)
	}
}

func TestListJobsFiltersAndPaginates(t *testing.T) {
	repository := openQueueTestDB(t)
	now := time.Now().UTC()
	for _, uid := range []string{"a1", "a2"} {
		if _, err := repository.EnqueueTest("u1", uid, now); err != nil {
			t.Fatal(err)
		}
	}
	page, err := repository.ListJobs("u1", domain.JobFilter{DouyinUID: "a1", Source: "test", Status: "queued", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Jobs) != 1 || page.Jobs[0].DouyinUID != "a1" {
		t.Fatalf("unexpected page: %+v", page)
	}
}

func TestQueuedJobKeepsMessageTimeFormatSnapshot(t *testing.T) {
	repository := openQueueTestDB(t)
	now := time.Now().UTC()
	if _, err := repository.DB.Exec(`UPDATE automation_settings SET include_real_time=1,message_time_format='compact' WHERE douyin_uid='a1'`); err != nil {
		t.Fatal(err)
	}
	queued, err := repository.EnqueueTest("u1", "a1", now)
	if err != nil {
		t.Fatal(err)
	}
	if queued.MessageTimeFormat != "compact" {
		t.Fatalf("queued format=%q", queued.MessageTimeFormat)
	}
	if _, err = repository.DB.Exec(`UPDATE automation_settings SET include_real_time=0,message_time_format='none' WHERE douyin_uid='a1'`); err != nil {
		t.Fatal(err)
	}
	claimed, err := repository.ClaimNext(now)
	if err != nil {
		t.Fatal(err)
	}
	if claimed.MessageTimeFormat != "compact" {
		t.Fatalf("claimed format=%q, queue snapshot changed with settings", claimed.MessageTimeFormat)
	}
}

func TestWhitespaceOnlyMessageCannotEnterTestQueue(t *testing.T) {
	repository := openQueueTestDB(t)
	now := time.Now().UTC()
	if _, err := repository.DB.Exec("UPDATE automation_settings SET message_text='  ' WHERE douyin_uid='a1'"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.EnqueueTest("u1", "a1", now); !errors.Is(err, application.ErrMessageEmpty) {
		t.Fatalf("whitespace-only message enqueue error=%v", err)
	}
}

func TestWhitespaceOnlyLegacyMessageCannotEnterScheduledQueue(t *testing.T) {
	repository := openQueueTestDB(t)
	if _, err := repository.DB.Exec("UPDATE douyin_accounts SET automatic_sending_enabled=1 WHERE uid='a1'"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec("UPDATE automation_settings SET message_text=? WHERE douyin_uid='a1'", "\n\t"); err != nil {
		t.Fatal(err)
	}
	location, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 9, 27, 11, 16, 0, 0, location)
	count, err := repository.EnqueueDueScheduled(now, 10*time.Minute)
	if err != nil || count != 0 {
		t.Fatalf("whitespace-only scheduled message count=%d err=%v", count, err)
	}
}

func TestTestRunsHaveNoSeparateDailyCountLimit(t *testing.T) {
	repository := openQueueTestDB(t)
	now := time.Date(2026, 9, 27, 11, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	for index := 0; index < 4; index++ {
		if _, err := repository.EnqueueTest("u1", "a1", now); err != nil {
			t.Fatalf("test run %d: %v", index+1, err)
		}
	}
	var queued int
	if err := repository.DB.QueryRow("SELECT COUNT(*) FROM execution_queue WHERE owner_user_id='u1' AND douyin_uid='a1' AND source='test'").Scan(&queued); err != nil || queued != 4 {
		t.Fatalf("queued test runs=%d err=%v", queued, err)
	}
}

func TestCredentialStatusBlocksQueueBeforeBrowserWork(t *testing.T) {
	repository := openQueueTestDB(t)
	now := time.Date(2026, 9, 27, 11, 0, 0, 0, time.FixedZone("CST", 8*60*60))

	if _, err := repository.DB.Exec("UPDATE douyin_accounts SET credential_status='invalid' WHERE uid='a1'"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.EnqueueTest("u1", "a1", now); !errors.Is(err, application.ErrCredentialInvalid) {
		t.Fatalf("invalid credential enqueue error=%v", err)
	}
	if _, err := repository.DB.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,message_text)
	  VALUES('u1','a1','test',?,'hello')`, now.UTC().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.ClaimNext(now); !errors.Is(err, application.ErrQueueEmpty) {
		t.Fatalf("invalid queued job was claimed: %v", err)
	}
	var status, failure string
	if err := repository.DB.QueryRow("SELECT status,failure_message FROM execution_queue WHERE douyin_uid='a1'").Scan(&status, &failure); err != nil {
		t.Fatal(err)
	}
	if status != "cancelled" || failure == "" {
		t.Fatalf("blocked queued job status=%s failure=%q", status, failure)
	}
}

func TestCheckingCredentialWaitsAndUnknownMayRun(t *testing.T) {
	repository := openQueueTestDB(t)
	now := time.Now().UTC()
	if _, err := repository.DB.Exec("UPDATE douyin_accounts SET credential_status='checking' WHERE uid='a1'"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.EnqueueTest("u1", "a1", now); !errors.Is(err, application.ErrCredentialChecking) {
		t.Fatalf("checking credential enqueue error=%v", err)
	}
	if _, err := repository.DB.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,message_text)
	  VALUES('u1','a1','test',?,'hello')`, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.ClaimNext(now); !errors.Is(err, application.ErrQueueEmpty) {
		t.Fatalf("checking credential job should wait: %v", err)
	}
	var queuedStatus string
	if err := repository.DB.QueryRow("SELECT status FROM execution_queue WHERE douyin_uid='a1'").Scan(&queuedStatus); err != nil || queuedStatus != "queued" {
		t.Fatalf("checking credential queue status=%s err=%v", queuedStatus, err)
	}
	if _, err := repository.DB.Exec("UPDATE douyin_accounts SET credential_status='unknown' WHERE uid='a1'"); err != nil {
		t.Fatal(err)
	}
	claimed, err := repository.ClaimNext(now)
	if err != nil || claimed.DouyinUID != "a1" {
		t.Fatalf("unknown credential should release waiting job: job=%+v err=%v", claimed, err)
	}
	if err = repository.Complete(claimed.ID, "", "", now); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.EnqueueTest("u1", "a1", now); err != nil {
		t.Fatalf("unknown credential should allow preflight: %v", err)
	}
}

func TestScheduledCatchupIsIdempotent(t *testing.T) {
	repository := openQueueTestDB(t)
	if _, err := repository.DB.Exec("UPDATE douyin_accounts SET automatic_sending_enabled=1 WHERE uid='a1'"); err != nil {
		t.Fatal(err)
	}
	location, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 9, 27, 11, 16, 0, 0, location)
	count, err := repository.EnqueueDueScheduled(now, 10*time.Minute)
	if err != nil || count != 1 {
		t.Fatalf("first enqueue count=%d err=%v", count, err)
	}
	var sequenceBefore int64
	if err = repository.DB.QueryRow("SELECT seq FROM sqlite_sequence WHERE name='execution_queue'").Scan(&sequenceBefore); err != nil {
		t.Fatal(err)
	}
	count, err = repository.EnqueueDueScheduled(now, 10*time.Minute)
	if err != nil || count != 0 {
		t.Fatalf("duplicate enqueue count=%d err=%v", count, err)
	}
	var sequenceAfter int64
	if err = repository.DB.QueryRow("SELECT seq FROM sqlite_sequence WHERE name='execution_queue'").Scan(&sequenceAfter); err != nil || sequenceAfter != sequenceBefore {
		t.Fatalf("duplicate check advanced sequence: before=%d after=%d err=%v", sequenceBefore, sequenceAfter, err)
	}
	if _, err = repository.DB.Exec("DELETE FROM execution_queue"); err != nil {
		t.Fatal(err)
	}
	count, err = repository.EnqueueDueScheduled(now.Add(6*time.Minute), 10*time.Minute)
	if err != nil || count != 0 {
		t.Fatalf("expired catchup count=%d err=%v", count, err)
	}
	var status, failure string
	if err = repository.DB.QueryRow("SELECT status,failure_message FROM execution_queue").Scan(&status, &failure); err != nil || status != "cancelled" || failure == "" {
		t.Fatalf("missed schedule was not recorded: status=%s failure=%q err=%v", status, failure, err)
	}
}

func TestScheduledRunsAreLimitedToTwoPerDouyinAndDay(t *testing.T) {
	repository := openQueueTestDB(t)
	if _, err := repository.DB.Exec("UPDATE douyin_accounts SET automatic_sending_enabled=1 WHERE uid='a1'"); err != nil {
		t.Fatal(err)
	}
	location, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 9, 27, 11, 16, 0, 0, location)
	for index, minute := range []int{671, 672, 673} {
		if _, err := repository.DB.Exec("UPDATE automation_settings SET schedule_first_minute=? WHERE douyin_uid='a1'", minute); err != nil {
			t.Fatal(err)
		}
		count, err := repository.EnqueueDueScheduled(now, 10*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if index < 2 && count != 1 {
			t.Fatalf("scheduled occurrence %d count=%d", index+1, count)
		}
		if index == 2 && count != 0 {
			t.Fatalf("third scheduled occurrence bypassed daily limit: count=%d", count)
		}
	}
	localDate, scheduled, err := repository.DailyOperationUsage("u1", "a1", now)
	if err != nil || localDate != "2026-09-27" || scheduled != 2 {
		t.Fatalf("usage date=%s scheduled=%d err=%v", localDate, scheduled, err)
	}
	dayStart := time.Date(2026, 9, 27, 0, 0, 0, 0, location)
	var cancelled, active int
	if err = repository.DB.QueryRow(`SELECT COALESCE(SUM(status='cancelled'),0),COALESCE(SUM(status<>'cancelled'),0)
	  FROM execution_queue WHERE douyin_uid='a1' AND scheduled_for>=? AND scheduled_for<?`,
		dayStart.UTC().UnixMilli(), dayStart.AddDate(0, 0, 1).UTC().UnixMilli()).Scan(&cancelled, &active); err != nil {
		t.Fatal(err)
	}
	if cancelled != 1 || active != 2 {
		t.Fatalf("cancelled=%d active=%d", cancelled, active)
	}
}

func TestAdministratorControlsRealSending(t *testing.T) {
	repository := openQueueTestDB(t)
	enabled, err := repository.RealSendingEnabled()
	if err != nil || enabled {
		t.Fatalf("default enabled=%v err=%v", enabled, err)
	}
	if err = repository.SetRealSendingEnabled("u1", true, time.Now()); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("ordinary user changed switch: %v", err)
	}
	if err = repository.SetRealSendingEnabled("admin", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	enabled, err = repository.RealSendingEnabled()
	if err != nil || !enabled {
		t.Fatalf("enabled=%v err=%v", enabled, err)
	}
}

func TestScheduledRetrySafetyAndDailyCap(t *testing.T) {
	repository := openQueueTestDB(t)
	if _, err := repository.DB.Exec("UPDATE douyin_accounts SET automatic_sending_enabled=1 WHERE uid='a1'"); err != nil {
		t.Fatal(err)
	}
	location, _ := time.LoadLocation("Asia/Shanghai")
	scheduled := time.Date(2026, 9, 27, 8, 30, 0, 0, location)
	now := scheduled.Add(2 * time.Minute)
	if _, err := repository.DB.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,scheduled_for,status,message_text,timezone,occurrence_key)
	  VALUES('u1','a1','scheduled',?,?,'completed','hello','Asia/Shanghai','scheduled:a1:2026-09-27:510')`,
		scheduled.UTC().UnixMilli(), scheduled.UTC().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	var jobID int64
	if err := repository.DB.QueryRow(`SELECT id FROM execution_queue WHERE occurrence_key='scheduled:a1:2026-09-27:510'`).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	job := domain.Job{
		ID: jobID, OwnerID: "u1", DouyinUID: "a1", Source: "scheduled",
		ScheduledFor: &scheduled, MessageText: "hello", Timezone: "Asia/Shanghai",
	}

	insertRun := func(runID, status string, verified, unknown int, code string, retryable bool) {
		if _, err := repository.DB.Exec(`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at)
		  VALUES(?, 'u1','a1','send','scheduled',?,json_object('verified_count',?,'unknown_count',?),?)`,
			runID, status, verified, unknown, now.UTC().UnixMilli()); err != nil {
			t.Fatal(err)
		}
		if code != "" {
			if _, err := repository.DB.Exec(`INSERT INTO automation_errors(run_id,code,phase,message,retryable,occurred_at,details_json)
			  VALUES(?,?,'initialization','err',?,?,'{}')`, runID, code, retryable, now.UTC().UnixMilli()); err != nil {
				t.Fatal(err)
			}
		}
	}

	// Non-retryable credential failure must never enqueue a retry.
	insertRun("run-cred", "aborted", 0, 0, "credential_invalid", false)
	if ok, err := repository.EnqueueScheduledRetry(job, "run-cred", now, 15*time.Minute); err != nil || ok {
		t.Fatalf("credential failure retried: ok=%v err=%v", ok, err)
	}

	// Cross-midnight retry must be skipped.
	insertRun("run-midnight", "aborted", 0, 0, "browser_open_failed", true)
	lateNow := time.Date(2026, 9, 27, 23, 55, 0, 0, location)
	if ok, err := repository.EnqueueScheduledRetry(job, "run-midnight", lateNow, 15*time.Minute); err != nil || ok {
		t.Fatalf("cross-midnight retry allowed: ok=%v err=%v", ok, err)
	}

	// Run with any persisted send intent must never retry.
	insertRun("run-sent-attempt", "aborted", 0, 0, "browser_open_failed", true)
	if _, err := repository.DB.Exec(`INSERT INTO quota_send_attempts(run_id,conversation_id,outcome,created_at,updated_at) VALUES('run-sent-attempt','c1','unknown',?,?)`, now.UTC().UnixMilli(), now.UTC().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if ok, err := repository.EnqueueScheduledRetry(job, "run-sent-attempt", now, 15*time.Minute); err != nil || ok {
		t.Fatalf("run with send intent retried: ok=%v err=%v", ok, err)
	}

	// Transient aborted run with zero sends enqueues exactly one retry 15m later.
	insertRun("run-transient", "aborted", 0, 0, "browser_open_failed", true)
	if ok, err := repository.EnqueueScheduledRetry(job, "run-transient", now, 15*time.Minute); err != nil || !ok {
		t.Fatalf("expected transient retry to be queued: ok=%v err=%v", ok, err)
	}

	// Daily scheduled usage must remain 1 (retry does not consume user's 2/day limit).
	_, used, err := repository.DailyOperationUsage("u1", "a1", now)
	if err != nil || used != 1 {
		t.Fatalf("retry polluted DailyOperationUsage: used=%d err=%v", used, err)
	}

	// Second retry on the same day is blocked by daily retry cap (max 1/day).
	insertRun("run-transient-2", "aborted", 0, 0, "browser_open_failed", true)
	if ok, err := repository.EnqueueScheduledRetry(job, "run-transient-2", now.Add(time.Minute), 15*time.Minute); err != nil || ok {
		t.Fatalf("daily retry cap bypassed: ok=%v err=%v", ok, err)
	}

	// Turning off automatic sending before ready_at cancels the queued retry on claim.
	if _, err = repository.DB.Exec("UPDATE douyin_accounts SET automatic_sending_enabled=0 WHERE uid='a1'"); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.ClaimNext(now.Add(16 * time.Minute)); !errors.Is(err, application.ErrQueueEmpty) {
		t.Fatalf("disabled retry should not be claimed: %v", err)
	}
	var retryStatus string
	if err = repository.DB.QueryRow(`SELECT status FROM execution_queue WHERE occurrence_key='scheduled:a1:2026-09-27:510:retry1'`).Scan(&retryStatus); err != nil || retryStatus != "cancelled" {
		t.Fatalf("expected disabled retry cancelled, got %s err=%v", retryStatus, err)
	}
}

func TestTierPriorityAndFreeDailyLimit(t *testing.T) {
	repository := openQueueTestDB(t)
	// Remove entitlements for u1 and u2 so we control tiers explicitly.
	if _, err := repository.DB.Exec(`DELETE FROM package_entitlements`); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('u3','300','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec(`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,automatic_sending_enabled,storage_state) VALUES('c1','u3','c1','c1',1,1,'{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec(`INSERT INTO automation_settings(douyin_uid,message_text,schedule_first_minute) VALUES('c1','hi',671)`); err != nil {
		t.Fatal(err)
	}
	// Add custom SVIP tier dynamically (priority 90).
	if _, err := repository.DB.Exec(`INSERT INTO plan_tier_configs(tier_code,display_name,daily_target_limit,daily_scheduled_runs,max_douyin_accounts,queue_priority,is_default,enabled,sort_order)
	  VALUES('svip','超级会员',100,2,5,90,0,1,20)`); err != nil {
		t.Fatal(err)
	}
	// u1=free, u2=member, u3=svip.
	now := time.Date(2026, 9, 27, 11, 16, 0, 0, time.FixedZone("CST", 8*60*60))
	if _, err := repository.DB.Exec(`INSERT INTO package_entitlements(owner_user_id,source,tier_code,validity_type,duration_days,starts_at,expires_at,created_at) VALUES
	  ('u2','admin_grant','member','duration',30,0,4102444800000,0),
	  ('u3','admin_grant','svip','duration',30,0,4102444800000,0)`); err != nil {
		t.Fatal(err)
	}
	// Free user u1 runs first in created_seq, but SVIP u3 and member u2 must jump ahead.
	for _, row := range [][2]string{{"u1", "a1"}, {"u2", "b1"}, {"u3", "c1"}} {
		if _, err := repository.DB.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,message_text) VALUES(?,?,'test',?,'hello')`,
			row[0], row[1], now.UTC().UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []string{"c1", "b1", "a1"} {
		job, err := repository.ClaimNext(now)
		if err != nil || job.DouyinUID != want {
			t.Fatalf("claim %d: got=%s want=%s err=%v", i, job.DouyinUID, want, err)
		}
		if err = repository.Complete(job.ID, "", "", now); err != nil {
			t.Fatal(err)
		}
	}
	// When free daily_target_limit=0, scheduler skips free user's automatic run if permanent balance is 0,
	// but still enqueues a free user who holds permanent quota.
	if _, err := repository.DB.Exec(`UPDATE douyin_accounts SET automatic_sending_enabled=1 WHERE uid IN ('a1','b1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec(`UPDATE plan_tier_configs SET daily_target_limit=0 WHERE tier_code='free'`); err != nil {
		t.Fatal(err)
	}
	count, err := repository.EnqueueDueScheduled(now, 10*time.Minute)
	if err != nil || count != 2 { // b1 (member) + c1 (svip); a1 (free=0, perm=0) skipped
		t.Fatalf("free=0 enqueue count=%d want=2 err=%v", count, err)
	}
	if _, err := repository.DB.Exec(`INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES('u1',1,10,?)`, now.UTC().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	count, err = repository.EnqueueDueScheduled(now, 10*time.Minute)
	if err != nil || count != 1 { // a1 now enqueued via permanent quota!
		t.Fatalf("free=0 with permanent quota enqueue count=%d want=1 err=%v", count, err)
	}
}

func TestSelectedModeWithZeroTargetsSkipsScheduledAndRejectsTest(t *testing.T) {
	repository := openQueueTestDB(t)
	now := time.Date(2026, 10, 4, 11, 11, 0, 0, time.FixedZone("CST", 8*3600))
	if _, err := repository.DB.Exec(`INSERT INTO douyin_conversation_snapshots(binding_id,douyin_uid,target_mode,sync_status)
	  VALUES((SELECT id FROM douyin_bindings WHERE owner_user_id='u1' AND douyin_uid='a1' AND ended_at IS NULL),'a1','selected','succeeded')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec(`UPDATE douyin_accounts SET automatic_sending_enabled=1 WHERE uid='a1'`); err != nil {
		t.Fatal(err)
	}
	count, err := repository.EnqueueDueScheduled(now, 10*time.Minute)
	if err != nil || count != 0 {
		t.Fatalf("expected 0 enqueued for selected mode with no targets, got count=%d err=%v", count, err)
	}
	if _, err = repository.EnqueueTest("u1", "a1", now); !errors.Is(err, application.ErrNoSelectedTargets) {
		t.Fatalf("expected ErrNoSelectedTargets on EnqueueTest, got %v", err)
	}
}
