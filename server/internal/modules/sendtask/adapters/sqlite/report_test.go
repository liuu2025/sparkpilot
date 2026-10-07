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
