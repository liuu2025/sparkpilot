package application

import (
	"context"
	"errors"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	sendtaskdomain "sparkpilot/server/internal/modules/sendtask/domain"
	"sync"
	"testing"
	"time"
)

type advancedFakeBrowser struct {
	fakeBrowser
	mu              sync.Mutex
	directOpenFail  map[string]bool
	directOpenCalls []string
	scrollCalls     []string
	unpinnedSent    []string
	waitTargetCalls int
	syncResult      automationdomain.PageState
}

func (b *advancedFakeBrowser) DirectOpen(_ context.Context, id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.directOpenCalls = append(b.directOpenCalls, id)
	if b.directOpenFail[id] {
		return errors.New("direct_open_unavailable")
	}
	b.current = id
	return nil
}

func (b *advancedFakeBrowser) LocateAndOpen(ctx context.Context, id string, index int) error {
	b.mu.Lock()
	b.scrollCalls = append(b.scrollCalls, id)
	b.mu.Unlock()
	return b.fakeBrowser.LocateAndOpen(ctx, id, index)
}

func (b *advancedFakeBrowser) SendTextUnpinned(_ context.Context, targetID, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.current != targetID {
		return automationapp.ErrConversationChanged
	}
	b.unpinnedSent = append(b.unpinnedSent, targetID)
	b.sent = append(b.sent, text)
	b.sentTargets = append(b.sentTargets, targetID)
	return nil
}

func (b *advancedFakeBrowser) WaitForTargets(_ context.Context, _ []string, onProgress func(automationdomain.PageState)) (automationdomain.PageState, bool, error) {
	b.mu.Lock()
	b.waitTargetCalls++
	state := b.snapshot
	b.mu.Unlock()
	if onProgress != nil {
		onProgress(state)
	}
	return state, false, nil
}

func (b *advancedFakeBrowser) SyncFullSnapshot(_ context.Context, _ func(automationdomain.PageState)) (automationdomain.PageState, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.syncResult, true, nil
}

type fakeSnapshotRepo struct {
	mu       sync.Mutex
	snapshot sendtaskdomain.ConversationSnapshot
	saved    sendtaskdomain.SyncResult
	mode     string
	selected []sendtaskdomain.ExecutionTarget
}

func (r *fakeSnapshotRepo) GetSnapshot(_, _ string) (sendtaskdomain.ConversationSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshot, nil
}
func (r *fakeSnapshotRepo) MarkSyncStarted(_, _ string, _ time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshot.SyncStatus = sendtaskdomain.SnapshotSyncSyncing
	return 1, nil
}
func (r *fakeSnapshotRepo) MarkSyncFailed(_ int64, msg string, _ time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshot.SyncStatus = sendtaskdomain.SnapshotSyncFailed
	r.snapshot.SyncError = msg
	return nil
}
func (r *fakeSnapshotRepo) SaveSyncResult(_ int64, _ string, result sendtaskdomain.SyncResult, _ time.Time) (sendtaskdomain.ConversationSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saved = result
	r.snapshot.SyncStatus = sendtaskdomain.SnapshotSyncSucceeded
	r.snapshot.TotalConvCount = result.TotalConvCount
	r.snapshot.SortedCount = result.SortedCount
	r.snapshot.DirectCount = result.DirectCount
	r.snapshot.GroupCount = result.GroupCount
	r.snapshot.PinnedCount = result.PinnedCount
	r.snapshot.SyncComplete = result.SyncComplete
	return r.snapshot, nil
}
func (r *fakeSnapshotRepo) UpdateSelection(_, _, mode string, _ []string, _ time.Time) (sendtaskdomain.ConversationSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshot.TargetMode = mode
	return r.snapshot, nil
}
func (r *fakeSnapshotRepo) UpdateTargetContents(_, _ string, _ []sendtaskdomain.SnapshotTargetContentItem, _ time.Time) (sendtaskdomain.ConversationSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshot, nil
}
func (r *fakeSnapshotRepo) ExecutionTargetConfig(_, _ string) (string, []sendtaskdomain.ExecutionTarget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.mode, r.selected, nil
}
func (r *fakeSnapshotRepo) ResolveAdminOwner(_, _ string) (string, error) { return "owner", nil }
func (r *fakeSnapshotRepo) AuditAdminAction(_, _, _, _ string) error      { return nil }

func TestSelectedModeUsesDirectOpenFallbackAndSkipsFastScan(t *testing.T) {
	state := automationdomain.PageState{
		AccountUID: "uid",
		Conversations: []automationdomain.Conversation{
			{ID: "non-pinned-a", Type: 1, Pinned: false, Name: "非置顶好友"},
			{ID: "non-pinned-b", Type: 2, Pinned: false, Name: "非置顶群"},
		},
		SortedIDs: []string{"other-1", "other-2", "non-pinned-a", "other-3", "non-pinned-b"},
	}
	browser := &advancedFakeBrowser{
		fakeBrowser:    fakeBrowser{snapshot: state, runtime: state, fail: map[string]bool{}},
		directOpenFail: map[string]bool{"non-pinned-b": true},
	}
	service := newTestService(browser, &memoryRuns{runs: make(map[string]sendtaskdomain.Run)})
	finished, err := service.Execute(sendtaskdomain.ExecutionRequest{
		OwnerID:     "owner",
		DouyinUID:   "uid",
		Source:      "scheduled",
		MessageText: "hello",
		Timezone:    "Asia/Shanghai",
		TargetMode:  sendtaskdomain.TargetModeSelected,
		SelectedTargets: []sendtaskdomain.ExecutionTarget{
			{ConversationID: "non-pinned-a", ConversationType: 1, DisplayName: "非置顶好友"},
			{ConversationID: "non-pinned-b", ConversationType: 2, DisplayName: "非置顶群"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != sendtaskdomain.RunCompleted || finished.VerifiedCount != 2 || finished.FailedCount != 0 {
		t.Fatalf("unexpected run result: %+v", finished)
	}
	if browser.waitTargetCalls != 1 {
		t.Fatalf("expected targeted wait to be used once, got %d", browser.waitTargetCalls)
	}
	if len(browser.unpinnedSent) != 2 {
		t.Fatalf("expected both unpinned targets sent via SendTextUnpinned, got %v", browser.unpinnedSent)
	}
	if len(browser.scrollCalls) != 1 || browser.scrollCalls[0] != "non-pinned-b" {
		t.Fatalf("expected fallback scroll only for non-pinned-b, got %v", browser.scrollCalls)
	}
	if finished.Targets[0].LocateMethod != "direct_open" || finished.Targets[1].LocateMethod != "scroll_click_fallback" {
		t.Fatalf("unexpected locate methods: %s, %s", finished.Targets[0].LocateMethod, finished.Targets[1].LocateMethod)
	}
	if finished.Timing.SnapshotConvCount != 2 || finished.Timing.SnapshotSortedCount != 5 {
		t.Fatalf("expected snapshot diagnostics recorded: %+v", finished.Timing)
	}
}

func TestSelectedModeRejectsEmptyTargetSelection(t *testing.T) {
	service := newTestService(&fakeBrowser{}, &memoryRuns{runs: make(map[string]sendtaskdomain.Run)})
	service.SetSnapshots(&fakeSnapshotRepo{mode: sendtaskdomain.TargetModeSelected, selected: nil})
	_, err := service.Execute(sendtaskdomain.ExecutionRequest{
		OwnerID: "owner", DouyinUID: "uid", Source: "scheduled", MessageText: "hi", Timezone: "Asia/Shanghai",
	})
	if !errors.Is(err, ErrNoSelectedTargets) {
		t.Fatalf("expected ErrNoSelectedTargets, got %v", err)
	}
}

func TestStartSnapshotSyncFiltersSortedAndCapturesMemberCount(t *testing.T) {
	memberCount := 477
	browser := &advancedFakeBrowser{
		syncResult: automationdomain.PageState{
			AccountUID: "uid",
			Conversations: []automationdomain.Conversation{
				{ID: "d1", Type: 1, Pinned: true, Name: "好友A"},
				{ID: "g1", Type: 2, Pinned: false, Name: "群A", MemberCount: &memberCount},
				{ID: "stranger", Type: 1, Pinned: false, Name: "陌生人"},
			},
			SortedIDs: []string{"d1", "g1"},
		},
	}
	repo := &fakeSnapshotRepo{}
	service := newTestService(browser, &memoryRuns{runs: make(map[string]sendtaskdomain.Run)})
	service.SetSnapshots(repo)
	if _, err := service.StartSnapshotSync("owner", "uid"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap, _ := repo.GetSnapshot("owner", "uid")
		if snap.SyncStatus == sendtaskdomain.SnapshotSyncSucceeded {
			if repo.saved.TotalConvCount != 3 || repo.saved.SortedCount != 2 || repo.saved.DirectCount != 1 || repo.saved.GroupCount != 1 {
				t.Fatalf("unexpected sync counts: %+v", repo.saved)
			}
			if len(repo.saved.Items) != 2 || repo.saved.Items[1].MemberCount == nil || *repo.saved.Items[1].MemberCount != 477 {
				t.Fatalf("expected group member count preserved: %+v", repo.saved.Items)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("snapshot sync did not finish")
}
