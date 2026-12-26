package sqlite

import (
	"fmt"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func TestReportPaginationSummaryAndLifecycleIsolation(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('owner','100001','user','s','h'),('other','100002','user','s','h'),('admin','100000','admin','s','h');
 INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state) VALUES('dy','owner','12345','长昵称',1,'{}')`)
	if err != nil {
		t.Fatal(err)
	}
	repo := RunRepository{DB: db}
	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		run := domain.Run{ID: fmt.Sprintf("run-%d", i), OwnerID: "owner", DouyinUID: "dy", Mode: "send", Source: "test", Status: domain.RunCompletedWithErrors, CreatedAt: now, SnapshotTargetCount: 4, SelectedTargetCount: 3, SkippedDailyLimitCount: 1, VerifiedCount: 1, FailedCount: 1, UnknownCount: 1,
			Targets: []domain.Target{{ConversationID: "a", Status: domain.TargetSent, FastScanSeen: true, LocateAttempts: 1}, {ConversationID: "b", Status: domain.TargetSendFailed, FastScanSeen: true, LocateAttempts: 2}, {ConversationID: "c", Status: domain.TargetSendUnknown, LocateMethod: "precise_fallback"}, {ConversationID: "d", Status: domain.TargetSkippedDailyLimit}}}
		if err = repo.Save(run); err != nil {
			t.Fatal(err)
		}
	}
	f := domain.RunFilter{Limit: 1, Offset: 1}
	page, err := repo.QueryRuns("owner", false, f)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Runs) != 1 || page.Runs[0].ID != "run-1" || len(page.Runs[0].Targets) != 0 {
		t.Fatalf("page=%+v", page)
	}
	if page.Runs[0].MethodCounts.Fast != 1 || page.Runs[0].MethodCounts.Fallback != 2 {
		t.Fatalf("methods=%+v", page.Runs[0].MethodCounts)
	}
	summary, err := repo.SummarizeRuns("owner", false, f)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != 3 || summary.Success != 3 || summary.Failed != 3 || summary.Unknown != 3 || summary.Fast != 3 || summary.Fallback != 6 || summary.Selected != 9 {
		t.Fatalf("summary=%+v", summary)
	}
	f.Query = "长昵称"
	page, err = repo.QueryRuns("admin", true, f)
	if err != nil || page.Total != 3 {
		t.Fatalf("search=%+v err=%v", page, err)
	}
	f.Query = "%"
	page, err = repo.QueryRuns("admin", true, f)
	if err != nil || page.Total != 0 {
		t.Fatalf("wildcard search escaped incorrectly: %v %v", page, err)
	}
	f.Query = ""
	page, err = repo.QueryRuns("other", false, f)
	if err != nil || page.Total != 0 {
		t.Fatalf("other owner leak %v %v", page, err)
	}
	if _, err = repo.QueryRuns("owner", true, f); err == nil {
		t.Fatal("non-admin queried all records")
	}
	// Cancel and register again: historical account number remains, old lifecycle stays hidden.
	_, err = db.Exec(`UPDATE douyin_bindings SET ended_at=?,end_reason='platform_account_cancelled' WHERE douyin_uid='dy';
 UPDATE platform_account_lifecycles SET ended_at=?,end_reason='cancelled' WHERE user_id='owner';
 UPDATE platform_users SET account_lifecycle_no=2 WHERE id='owner';
 INSERT INTO platform_account_lifecycles(user_id,lifecycle_no,started_at) VALUES('owner',2,?);
 INSERT INTO douyin_bindings(douyin_uid,owner_user_id,owner_lifecycle_no,started_at) VALUES('dy','owner',2,?)`, now.UnixMilli(), now.UnixMilli(), now.UnixMilli(), now.UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	page, err = repo.QueryRuns("owner", false, f)
	if err != nil || page.Total != 0 {
		t.Fatalf("lifecycle leak %v %v", page, err)
	}
	summary, err = repo.SummarizeRuns("owner", false, f)
	if err != nil || summary.Total != 0 {
		t.Fatalf("summary lifecycle leak %v %v", summary, err)
	}
	page, err = repo.QueryRuns("admin", true, f)
	if err != nil || page.Total != 3 || page.Runs[0].OwnerState != "cancelled" {
		t.Fatalf("admin historical state %v %v", page, err)
	}
	detail, err := repo.GetAll("admin", "run-0")
	if err != nil || detail.AccountDouyinID != "12345" || detail.OwnerState != "cancelled" {
		t.Fatalf("detail display metadata: %+v %v", detail, err)
	}
	// A dry-run checks targets; its failures must not inflate real-send failures.
	detail.ID, detail.Mode = "dry-run", "dry_run"
	detail.BindingID = 0
	if err = repo.Save(detail); err != nil {
		t.Fatal(err)
	}
	summary, err = repo.SummarizeRuns("admin", true, f)
	if err != nil || summary.Success != 3 || summary.Failed != 3 || summary.DryVerified != 1 || summary.DryFailed != 1 {
		t.Fatalf("dry/send summary separation: %+v %v", summary, err)
	}
}

func TestReportSeparatesRecoveredCompletionFromPartialErrors(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
 ('owner','100001','user','s','h'),('admin','100000','admin','s','h');
 INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state)
 VALUES('dy','owner','12345','测试账号',1,'{}')`)
	if err != nil {
		t.Fatal(err)
	}
	repo := RunRepository{DB: db}
	now := time.Now().UTC()
	recovered := domain.Run{
		ID: "recovered", OwnerID: "owner", DouyinUID: "dy", Mode: "send", Source: "scheduled",
		Status: domain.RunCompletedWithErrors, CreatedAt: now, SelectedTargetCount: 2, VerifiedCount: 2,
		GlobalRecoveryAttempts: 1, Targets: []domain.Target{},
	}
	partial := domain.Run{
		ID: "partial", OwnerID: "owner", DouyinUID: "dy", Mode: "send", Source: "scheduled",
		Status: domain.RunCompletedWithErrors, CreatedAt: now.Add(time.Second), SelectedTargetCount: 2,
		VerifiedCount: 1, FailedCount: 1, Targets: []domain.Target{},
	}
	if err = repo.Save(recovered); err != nil {
		t.Fatal(err)
	}
	partial.BindingID = recovered.BindingID
	if err = repo.Save(partial); err != nil {
		t.Fatal(err)
	}

	filter := domain.RunFilter{Status: "completed_recovered", Limit: 20}
	page, err := repo.QueryRuns("admin", true, filter)
	if err != nil || page.Total != 1 || len(page.Runs) != 1 || page.Runs[0].ID != recovered.ID {
		t.Fatalf("recovered filter: page=%+v err=%v", page, err)
	}
	filter.Status = "completed_with_errors"
	page, err = repo.QueryRuns("admin", true, filter)
	if err != nil || page.Total != 1 || len(page.Runs) != 1 || page.Runs[0].ID != partial.ID {
		t.Fatalf("partial-error filter: page=%+v err=%v", page, err)
	}
	filter.Status = ""
	summary, err := repo.SummarizeRuns("admin", true, filter)
	if err != nil || summary.Total != 2 || summary.Recovered != 1 || summary.WithErrors != 1 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
}

func TestReportLegacyAndModernRunsCoexist(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
 ('owner','100001','user','s','h'),('admin','100000','admin','s','h');
 INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state)
 VALUES('dy','owner','12345','兼容账号',1,'{}')`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	var bindingID int64
	if err = db.QueryRow(`SELECT id FROM douyin_bindings WHERE douyin_uid='dy' AND ended_at IS NULL`).Scan(&bindingID); err != nil {
		t.Fatal(err)
	}
	// Legacy v21 run: no method_counts_saved, targets embedded in payload_json, plus rows in automation_targets.
	legacyPayload := `{"id":"legacy-1","owner_id":"owner","douyin_uid":"dy","mode":"send","source":"scheduled","status":"completed","selected_target_count":2,"verified_count":2,"targets":[{"conversation_id":"c1","status":"sent","fast_scan_seen":true,"locate_attempts":1},{"conversation_id":"c2","status":"sent","locate_method":"precise_fallback","locate_attempts":2}]}`
	if _, err = db.Exec(`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at,binding_id)
		VALUES('legacy-1','owner','dy','send','scheduled','completed',?,?,?)`, legacyPayload, now.UnixMilli(), bindingID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO automation_targets(run_id,conversation_id,status,conversation_type,snapshot_index,locate_attempts,send_attempts,updated_at,payload_json) VALUES
		('legacy-1','c1','sent',1,0,1,1,?,'{"conversation_id":"c1","status":"sent","fast_scan_seen":true,"locate_attempts":1}'),
		('legacy-1','c2','sent',1,1,2,1,?,'{"conversation_id":"c2","status":"sent","locate_method":"precise_fallback","locate_attempts":2}')`,
		now.UnixMilli(), now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	// Modern v22 run with direct_open and scroll_click_fallback saved via repo.Save (method_counts_saved=true, targets stripped from payload_json).
	repo := RunRepository{DB: db}
	modern := domain.Run{
		ID: "modern-1", OwnerID: "owner", DouyinUID: "dy", Mode: "send", Source: "scheduled",
		Status: domain.RunCompleted, CreatedAt: now.Add(time.Second), SelectedTargetCount: 3, VerifiedCount: 3,
		Targets: []domain.Target{
			{ConversationID: "m1", Status: domain.TargetSent, LocateMethod: "direct_open", LocateAttempts: 1},
			{ConversationID: "m2", Status: domain.TargetSent, LocateMethod: "direct_open", LocateAttempts: 1},
			{ConversationID: "m3", Status: domain.TargetSent, LocateMethod: "scroll_click_fallback", LocateAttempts: 2},
		},
	}
	if err = repo.Save(modern); err != nil {
		t.Fatal(err)
	}
	// Mixed QueryRuns returns exact legacy and modern method counts.
	page, err := repo.QueryRuns("owner", false, domain.RunFilter{Limit: 10})
	if err != nil || page.Total != 2 || len(page.Runs) != 2 {
		t.Fatalf("QueryRuns page=%+v err=%v", page, err)
	}
	if page.Runs[0].ID != "modern-1" || page.Runs[0].MethodCounts.DirectOpen != 2 || page.Runs[0].MethodCounts.ScrollFallback != 1 {
		t.Fatalf("modern method counts mismatch: %+v", page.Runs[0].MethodCounts)
	}
	if page.Runs[1].ID != "legacy-1" || page.Runs[1].MethodCounts.Fast != 1 || page.Runs[1].MethodCounts.Fallback != 1 {
		t.Fatalf("legacy method counts mismatch: %+v", page.Runs[1].MethodCounts)
	}
	// Mixed SummarizeRuns combines both paths accurately.
	summary, err := repo.SummarizeRuns("owner", false, domain.RunFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != 2 || summary.Success != 5 || summary.Fast != 1 || summary.Fallback != 1 || summary.DirectOpen != 2 || summary.ScrollFallback != 1 {
		t.Fatalf("mixed summary mismatch: %+v", summary)
	}
	// GetMetadata strips targets but keeps method counts; Get loads targets from automation_targets when stripped.
	meta, err := repo.GetMetadata("owner", false, "modern-1")
	if err != nil || len(meta.Targets) != 0 || meta.MethodCounts.DirectOpen != 2 || meta.MethodCounts.ScrollFallback != 1 {
		t.Fatalf("GetMetadata modern=%+v err=%v", meta, err)
	}
	full, err := repo.Get("owner", "modern-1")
	if err != nil || len(full.Targets) != 3 {
		t.Fatalf("Get modern targets=%d err=%v", len(full.Targets), err)
	}
	// QueryTargets paginates SQL-side against automation_targets.
	tPage, err := repo.QueryTargets("owner", false, "modern-1", "success", 2, 1)
	if err != nil || tPage.Total != 3 || len(tPage.Targets) != 2 || tPage.Targets[0].ConversationID != "m2" {
		t.Fatalf("QueryTargets page=%+v err=%v", tPage, err)
	}
	// Legacy run with embedded targets and empty automation_targets row still loads cleanly via Get/GetAll.
	legacyEmbeddedOnly := `{"id":"legacy-embedded","owner_id":"owner","douyin_uid":"dy","mode":"send","source":"scheduled","status":"completed","selected_target_count":1,"verified_count":1,"targets":[{"conversation_id":"e1","status":"sent"}]}`
	if _, err = db.Exec(`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at,binding_id)
		VALUES('legacy-embedded','owner','dy','send','scheduled','completed',?,?,?)`, legacyEmbeddedOnly, now.Add(-time.Second).UnixMilli(), bindingID); err != nil {
		t.Fatal(err)
	}
	emb, err := repo.Get("owner", "legacy-embedded")
	if err != nil || len(emb.Targets) != 1 || emb.Targets[0].ConversationID != "e1" {
		t.Fatalf("legacy embedded Get=%+v err=%v", emb, err)
	}
}
