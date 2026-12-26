package sqlite

import (
	"encoding/json"
	"path/filepath"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"sparkpilot/server/internal/platform/database"
	"strings"
	"testing"
	"time"
)

func setupSnapshotTestDB(t *testing.T) (SnapshotRepository, func()) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().UnixMilli()
	stmts := []string{
		`INSERT INTO platform_users(id,account,role,password_salt,password_hash,status,auth_method,account_lifecycle_no)
		 VALUES('owner-1','100001','user','salt','hash','active','external',1)`,
		`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,automatic_sending_enabled,storage_state,credential_status,active)
		 VALUES('dy-1','owner-1','123456','测试号',1,0,X'7B7D','valid',1)`,
	}
	for _, stmt := range stmts {
		if _, err = db.Exec(stmt); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	_ = now
	return SnapshotRepository{DB: db}, func() { _ = db.Close() }
}

func intPtr(v int) *int { return &v }

func TestSnapshotRepositoryPreservesSelectionAndHidesInternalIDs(t *testing.T) {
	repo, cleanup := setupSnapshotTestDB(t)
	defer cleanup()

	now := time.Now().UTC()
	bindingID, err := repo.MarkSyncStarted("owner-1", "dy-1", now)
	if err != nil {
		t.Fatal(err)
	}
	firstSync := domain.SyncResult{
		TotalConvCount: 35,
		SortedCount:    30,
		DirectCount:    1,
		GroupCount:     1,
		PinnedCount:    1,
		SyncComplete:   true,
		SyncElapsedMS:  12345,
		Items: []domain.SyncedConversation{
			{ConversationID: "secret-conv-direct-1", ShortID: "short-1", ConversationType: 1, DisplayName: "好友甲", Pinned: true, SortedIndex: 0},
			{ConversationID: "secret-conv-group-2", ShortID: "short-2", ConversationType: 2, DisplayName: "测试群", MemberCount: intPtr(88), Pinned: false, SortedIndex: 12},
		},
	}
	saved, err := repo.SaveSyncResult(bindingID, "dy-1", firstSync, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Items) != 2 || saved.TargetMode != domain.TargetModePinned || !saved.SyncComplete {
		t.Fatalf("unexpected saved snapshot: %+v", saved)
	}

	// Public JSON serialization must never leak internal conversation IDs.
	raw, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-conv-direct-1") || strings.Contains(string(raw), "short-1") {
		t.Fatalf("snapshot JSON leaked internal conversation identifiers: %s", string(raw))
	}

	// Select the non-pinned group chat and switch to selected mode.
	var groupKey string
	for _, item := range saved.Items {
		if item.ConversationType == 2 {
			groupKey = item.ItemKey
		}
	}
	updated, err := repo.UpdateSelection("owner-1", "dy-1", domain.TargetModeSelected, []string{groupKey}, now.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if updated.TargetMode != domain.TargetModeSelected || updated.SelectedCount != 1 {
		t.Fatalf("unexpected updated selection: %+v", updated)
	}

	// Reject unknown keys belonging to another binding/account.
	if _, err = repo.UpdateSelection("owner-1", "dy-1", domain.TargetModeSelected, []string{"bad-key"}, now.Add(3*time.Second)); err == nil {
		t.Fatal("expected invalid key error")
	}

	// Re-sync: group remains selected with updated member count; direct chat is marked absent.
	secondSync := domain.SyncResult{
		TotalConvCount: 40,
		SortedCount:    32,
		DirectCount:    0,
		GroupCount:     2,
		PinnedCount:    0,
		SyncComplete:   true,
		SyncElapsedMS:  9876,
		Items: []domain.SyncedConversation{
			{ConversationID: "secret-conv-group-2", ConversationType: 2, DisplayName: "测试群（新）", MemberCount: intPtr(95), Pinned: false, SortedIndex: 5},
			{ConversationID: "secret-conv-group-3", ConversationType: 2, DisplayName: "新增群", MemberCount: intPtr(20), Pinned: false, SortedIndex: 6},
		},
	}
	resynced, err := repo.SaveSyncResult(bindingID, "dy-1", secondSync, now.Add(4*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if resynced.TargetMode != domain.TargetModeSelected || resynced.SelectedCount != 1 {
		t.Fatalf("re-sync should preserve mode and selected count: %+v", resynced)
	}
	for _, item := range resynced.Items {
		switch item.DisplayName {
		case "测试群（新）":
			if !item.Selected || !item.PresentInLastSync || item.MemberCount == nil || *item.MemberCount != 95 {
				t.Fatalf("group item not properly preserved/updated: %+v", item)
			}
		case "新增群":
			if item.Selected {
				t.Fatalf("newly discovered conversation must not be auto-selected: %+v", item)
			}
		case "好友甲":
			if item.PresentInLastSync {
				t.Fatalf("missing conversation should be marked absent: %+v", item)
			}
		}
	}

	mode, targets, err := repo.ExecutionTargetConfig("owner-1", "dy-1")
	if err != nil {
		t.Fatal(err)
	}
	if mode != domain.TargetModeSelected || len(targets) != 1 || targets[0].ConversationID != "secret-conv-group-2" {
		t.Fatalf("unexpected execution target config: mode=%s targets=%+v", mode, targets)
	}

	// RecoverInterruptedSyncs resets stuck syncing status.
	if _, err = repo.MarkSyncStarted("owner-1", "dy-1", now.Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	if err = repo.RecoverInterruptedSyncs(now.Add(6 * time.Second)); err != nil {
		t.Fatal(err)
	}
	afterRecover, err := repo.GetSnapshot("owner-1", "dy-1")
	if err != nil {
		t.Fatal(err)
	}
	if afterRecover.SyncStatus != domain.SnapshotSyncFailed {
		t.Fatalf("expected failed status after restart recovery, got %s", afterRecover.SyncStatus)
	}

	// UpdateDisplayName refreshes a renamed friend/group name without losing selection.
	if err = repo.UpdateDisplayName(bindingID, "secret-conv-group-2", "测试群（改名后）", now.Add(7*time.Second)); err != nil {
		t.Fatal(err)
	}
	afterRename, err := repo.GetSnapshot("owner-1", "dy-1")
	if err != nil {
		t.Fatal(err)
	}
	foundRenamed := false
	for _, item := range afterRename.Items {
		if item.DisplayName == "测试群（改名后）" {
			foundRenamed = true
			if !item.Selected {
				t.Fatalf("rename should preserve selected flag: %+v", item)
			}
		}
	}
	if !foundRenamed {
		t.Fatalf("expected renamed item in snapshot: %+v", afterRename.Items)
	}
}
