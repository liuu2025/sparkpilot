package application

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	sendtaskdomain "sparkpilot/server/internal/modules/sendtask/domain"
	subscriptiondomain "sparkpilot/server/internal/modules/subscription/domain"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeCredentials struct{ status string }

func (fakeCredentials) StorageState(string, string) ([]byte, error) { return []byte(`{}`), nil }
func (fakeCredentials) AccountActive(string, string) (bool, error)  { return true, nil }
func (f fakeCredentials) CredentialStatus(string, string) (string, error) {
	if f.status == "" {
		return "valid", nil
	}
	return f.status, nil
}

type fakeAllowances struct {
	result subscriptiondomain.Allowance
	err    error
}

func (fakeAllowances) BeginTargetSend(string, string, time.Time) error          { return nil }
func (fakeAllowances) FinishTargetSend(string, string, string, time.Time) error { return nil }

func (f fakeAllowances) ReserveDailyTargets(_ string, _ string, _ string, requested int, _ time.Time) (subscriptiondomain.Allowance, error) {
	if f.err != nil {
		return subscriptiondomain.Allowance{}, f.err
	}
	if f.result.Unlimited || f.result.Limit > 0 || f.result.Selected > 0 {
		return f.result, nil
	}
	return subscriptiondomain.Allowance{Unlimited: true, Selected: requested}, nil
}

type memoryRuns struct {
	mu   sync.Mutex
	runs map[string]sendtaskdomain.Run
}

func (r *memoryRuns) Save(run sendtaskdomain.Run) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runs[run.ID] = cloneRun(run)
	return nil
}
func (r *memoryRuns) Get(owner, id string) (sendtaskdomain.Run, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[id]
	if !ok || run.OwnerID != owner {
		return sendtaskdomain.Run{}, errors.New("missing")
	}
	return cloneRun(run), nil
}
func (r *memoryRuns) List(owner, uid string, limit, offset int) ([]sendtaskdomain.Run, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]sendtaskdomain.Run, 0)
	for _, run := range r.runs {
		if run.OwnerID == owner && (uid == "" || run.DouyinUID == uid) {
			result = append(result, cloneRun(run))
		}
	}
	return result, len(result), nil
}

type fakeScreenshots struct{}

func (fakeScreenshots) Save(string, []byte) (string, error) {
	return "0123456789abcdef0123456789abcdef", nil
}

type fakeCredentialRecorder struct{}

func (fakeCredentialRecorder) SaveCredentialResult(string, string, automationdomain.CredentialResult) error {
	return nil
}

type fakeBrowser struct {
	mu          sync.Mutex
	snapshot    automationdomain.PageState
	runtime     automationdomain.PageState
	current     string
	fail        map[string]bool
	sendFail    map[string]error
	sent        []string
	sentTargets []string
	credential  automationdomain.CredentialObservation
	readyErr    error
	locateDelay time.Duration
}

func (b *fakeBrowser) Open(context.Context, []byte, string) error { return nil }
func (b *fakeBrowser) WaitReady(context.Context) (automationdomain.PageState, error) {
	return b.snapshot, b.readyErr
}
func (b *fakeBrowser) State(context.Context) (automationdomain.PageState, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	state := b.runtime
	state.CurrentID = b.current
	return state, nil
}
func (b *fakeBrowser) InspectCredential(context.Context) (automationdomain.CredentialObservation, error) {
	if b.credential.UID != "" || b.credential.LoginPanelVisible || b.credential.VerificationVisible || b.credential.CaptchaVisible || b.credential.SkeletonVisible {
		return b.credential, nil
	}
	return automationdomain.CredentialObservation{UID: b.snapshot.AccountUID, SDKReady: true}, nil
}
func (b *fakeBrowser) LocateAndOpen(ctx context.Context, id string, _ int) error {
	if b.locateDelay > 0 {
		timer := time.NewTimer(b.locateDelay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail[id] {
		return automationapp.ErrRowIdentityUnavailable
	}
	b.current = id
	return nil
}
func (b *fakeBrowser) Screenshot(context.Context) ([]byte, error) { return []byte("png"), nil }
func (b *fakeBrowser) SendText(_ context.Context, targetID, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.current != targetID {
		return automationapp.ErrConversationChanged
	}
	if err := b.sendFail[b.current]; err != nil {
		return err
	}
	b.sent = append(b.sent, text)
	b.sentTargets = append(b.sentTargets, b.current)
	return nil
}
func (b *fakeBrowser) Close() {}

func conversation(id string, pinned bool) automationdomain.Conversation {
	return automationdomain.Conversation{ID: id, Type: 1, Pinned: pinned}
}

func waitFinished(t *testing.T, service *Service, owner, id string) sendtaskdomain.Run {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		run, err := service.Get(owner, id)
		if err == nil && runFinished(run.Status) {
			return run
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("run did not finish")
	return sendtaskdomain.Run{}
}

func newTestService(browser Browser, repository RunRepository) *Service {
	return New(func() Browser { return browser }, automationapp.NewCoordinator(), fakeCredentials{}, repository, fakeScreenshots{}, fakeCredentialRecorder{}, fakeAllowances{})
}

func TestDefinitiveCredentialFailureStopsBeforeBrowserCreation(t *testing.T) {
	for _, status := range []string{"invalid", "mismatch", "checking"} {
		t.Run(status, func(t *testing.T) {
			factoryCalls := 0
			repository := &memoryRuns{runs: make(map[string]sendtaskdomain.Run)}
			service := New(func() Browser {
				factoryCalls++
				return &fakeBrowser{}
			}, automationapp.NewCoordinator(), fakeCredentials{status: status}, repository, fakeScreenshots{}, fakeCredentialRecorder{}, fakeAllowances{})

			if _, err := service.StartDryRun("owner", "uid"); err == nil {
				t.Fatal("dry run accepted blocked credential")
			}
			if _, err := service.ExecuteWithStarted(sendtaskdomain.ExecutionRequest{OwnerID: "owner", DouyinUID: "uid"}, nil); err == nil {
				t.Fatal("send run accepted blocked credential")
			}
			if factoryCalls != 0 {
				t.Fatalf("browser factory called %d times", factoryCalls)
			}
			if len(repository.runs) != 0 {
				t.Fatalf("blocked credential created %d runs", len(repository.runs))
			}
		})
	}
}

func TestSingleTargetFailureDoesNotStopFollowingTarget(t *testing.T) {
	state := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true), conversation("b", true), conversation("c", true)}, SortedIDs: []string{"a", "b", "c"}}
	browser := &fakeBrowser{snapshot: state, runtime: state, fail: map[string]bool{"b": true}}
	repository := &memoryRuns{runs: make(map[string]sendtaskdomain.Run)}
	service := newTestService(browser, repository)
	started, err := service.StartDryRun("owner", "uid")
	if err != nil {
		t.Fatal(err)
	}
	finished := waitFinished(t, service, "owner", started.ID)
	if finished.VerifiedCount != 2 || finished.FailedCount != 1 || finished.Status != sendtaskdomain.RunCompletedWithErrors {
		t.Fatalf("unexpected result: verified=%d failed=%d status=%s", finished.VerifiedCount, finished.FailedCount, finished.Status)
	}
	if len(finished.Targets[1].Errors) == 0 || finished.Targets[1].Errors[0].ScreenshotURL == "" {
		t.Fatal("failed target has no screenshot")
	}
}

func TestInitializationUsesOneRecoveryAndPreservesSpecificError(t *testing.T) {
	browser := &fakeBrowser{readyErr: &automationapp.InitializationError{
		Code: "conversation_sync_timeout", Message: "等待聊天会话同步超时", Retryable: true,
		Details: map[string]any{"conversation_count": 0},
	}}
	repository := &memoryRuns{runs: make(map[string]sendtaskdomain.Run)}
	service := newTestService(browser, repository)
	started, err := service.StartDryRun("owner", "uid")
	if err != nil {
		t.Fatal(err)
	}
	finished := waitFinished(t, service, "owner", started.ID)
	if finished.Status != sendtaskdomain.RunAborted || finished.GlobalRecoveryAttempts != 1 {
		t.Fatalf("status=%s recoveries=%d", finished.Status, finished.GlobalRecoveryAttempts)
	}
	if len(finished.Errors) != 2 || finished.Errors[0].Code != "conversation_sync_timeout" {
		t.Fatalf("errors=%+v", finished.Errors)
	}
}

func TestCredentialFailureDoesNotRestart(t *testing.T) {
	browser := &fakeBrowser{readyErr: &automationapp.InitializationError{
		Code: "credential_invalid", Message: "登录凭证已失效，请重新登录", Retryable: false,
	}}
	repository := &memoryRuns{runs: make(map[string]sendtaskdomain.Run)}
	service := newTestService(browser, repository)
	started, err := service.StartDryRun("owner", "uid")
	if err != nil {
		t.Fatal(err)
	}
	finished := waitFinished(t, service, "owner", started.ID)
	if finished.GlobalRecoveryAttempts != 0 || len(finished.Errors) != 1 || finished.Errors[0].Code != "credential_invalid" {
		t.Fatalf("unexpected result: %+v", finished)
	}
}

func TestPinnedSetDiffIgnoresAddedAndStopsRemoved(t *testing.T) {
	snapshot := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true), conversation("b", true)}, SortedIDs: []string{"a", "b"}}
	runtime := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true), conversation("b", false), conversation("new", true)}, SortedIDs: []string{"new", "a", "b"}}
	browser := &fakeBrowser{snapshot: snapshot, runtime: runtime, fail: map[string]bool{}}
	repository := &memoryRuns{runs: make(map[string]sendtaskdomain.Run)}
	service := newTestService(browser, repository)
	started, err := service.StartDryRun("owner", "uid")
	if err != nil {
		t.Fatal(err)
	}
	finished := waitFinished(t, service, "owner", started.ID)
	if finished.IgnoredAddedPinnedCount != 1 || finished.VerifiedCount != 1 || finished.FailedCount != 1 {
		t.Fatalf("unexpected set diff result: %+v", finished)
	}
	if finished.Targets[1].Status != sendtaskdomain.TargetUnpinned {
		t.Fatalf("removed target status=%s", finished.Targets[1].Status)
	}
}

func TestSendFailureDoesNotStopFollowingPinnedTarget(t *testing.T) {
	state := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true), conversation("b", true), conversation("c", true)}, SortedIDs: []string{"a", "b", "c"}}
	browser := &fakeBrowser{snapshot: state, runtime: state, fail: map[string]bool{}, sendFail: map[string]error{"b": errors.New("rejected")}}
	repository := &memoryRuns{runs: make(map[string]sendtaskdomain.Run)}
	service := newTestService(browser, repository)
	finished, err := service.Execute(sendtaskdomain.ExecutionRequest{OwnerID: "owner", DouyinUID: "uid", Source: "test", MessageText: "hello", Timezone: "Asia/Shanghai"})
	if err != nil {
		t.Fatal(err)
	}
	if finished.VerifiedCount != 2 || finished.FailedCount != 1 || len(browser.sent) != 2 {
		t.Fatalf("unexpected send result: verified=%d failed=%d sent=%d", finished.VerifiedCount, finished.FailedCount, len(browser.sent))
	}
	if finished.Timing.ProcessingTimeoutMS != 0 {
		t.Fatalf("unlimited allowance unexpectedly received a total timeout: %d", finished.Timing.ProcessingTimeoutMS)
	}
	if finished.Targets[1].Status != sendtaskdomain.TargetSendFailed || len(finished.Targets[1].Errors) == 0 || finished.Targets[1].Errors[0].ScreenshotURL == "" {
		t.Fatalf("failed target was not recorded with screenshot: %+v", finished.Targets[1])
	}
	if finished.Targets[0].Status != sendtaskdomain.TargetSent || finished.Targets[0].ScreenshotURL == "" {
		t.Fatalf("sent target has no post-send screenshot: %+v", finished.Targets[0])
	}
	if finished.Targets[2].Status != sendtaskdomain.TargetSent || finished.Targets[2].ScreenshotURL == "" {
		t.Fatalf("last sent target has no post-send screenshot: %+v", finished.Targets[2])
	}
	if finished.Targets[2].SentAt != nil && finished.Targets[0].SentAt != nil &&
		finished.Targets[2].SentAt.Sub(*finished.Targets[0].SentAt) < postSendTargetInterval {
		t.Fatalf("expected at least %v gap between sent targets, got %v", postSendTargetInterval, finished.Targets[2].SentAt.Sub(*finished.Targets[0].SentAt))
	}
}

func TestFinalConversationMismatchPreventsSend(t *testing.T) {
	state := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true)}, SortedIDs: []string{"a"}}
	browser := &fakeBrowser{snapshot: state, runtime: state, fail: map[string]bool{}, sendFail: map[string]error{"a": automationapp.ErrConversationChanged}}
	service := newTestService(browser, &memoryRuns{runs: make(map[string]sendtaskdomain.Run)})
	finished, err := service.Execute(sendtaskdomain.ExecutionRequest{OwnerID: "owner", DouyinUID: "uid", Source: "test", MessageText: "hello", Timezone: "Asia/Shanghai"})
	if err != nil {
		t.Fatal(err)
	}
	if len(browser.sent) != 0 || finished.Targets[0].Status != sendtaskdomain.TargetConversationMismatch {
		t.Fatalf("final identity mismatch was not blocked: sent=%v target=%+v", browser.sent, finished.Targets[0])
	}
}

func TestDailyAllowanceKeepsFullSnapshotAndSkipsTailWithoutFailure(t *testing.T) {
	state := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{
		conversation("d", true), conversation("b", true), conversation("a", true), conversation("c", true),
	}, SortedIDs: []string{"a", "b", "c", "d"}}
	browser := &fakeBrowser{snapshot: state, runtime: state, fail: map[string]bool{}, sendFail: map[string]error{}}
	repository := &memoryRuns{runs: make(map[string]sendtaskdomain.Run)}
	allowance := fakeAllowances{result: subscriptiondomain.Allowance{Limit: 30, UsedBefore: 28, Selected: 2, UsedAfter: 30}}
	service := New(func() Browser { return browser }, automationapp.NewCoordinator(), fakeCredentials{}, repository, fakeScreenshots{}, fakeCredentialRecorder{}, allowance)
	finished, err := service.Execute(sendtaskdomain.ExecutionRequest{OwnerID: "owner", DouyinUID: "uid", Source: "test", MessageText: "hello", Timezone: "Asia/Shanghai"})
	if err != nil {
		t.Fatal(err)
	}
	if finished.SnapshotTargetCount != 4 || finished.SelectedTargetCount != 2 || finished.SkippedDailyLimitCount != 2 || finished.FailedCount != 0 {
		t.Fatalf("unexpected quota result: %+v", finished)
	}
	if len(browser.sent) != 2 || finished.Targets[2].Status != sendtaskdomain.TargetSkippedDailyLimit || finished.Targets[3].Status != sendtaskdomain.TargetSkippedDailyLimit {
		t.Fatalf("unexpected targets=%+v sent=%d", finished.Targets, len(browser.sent))
	}
	if len(browser.sentTargets) != 2 || browser.sentTargets[0] != "a" || browser.sentTargets[1] != "b" {
		t.Fatalf("quota did not select the first snapshot indexes: %v", browser.sentTargets)
	}
	if finished.Timing.ProcessingTimeoutMS != (10 * time.Minute).Milliseconds() {
		t.Fatalf("unexpected ordinary processing timeout: %d", finished.Timing.ProcessingTimeoutMS)
	}
	if finished.Targets[0].Timing.FirstAttemptAt == nil || finished.Targets[1].Timing.FirstAttemptAt == nil {
		t.Fatalf("selected targets did not record timing: %+v", finished.Targets)
	}
}

func TestFastScanMaximumUsesOnlySelectedTargets(t *testing.T) {
	targets := []sendtaskdomain.Target{
		{SnapshotIndex: 2, Status: sendtaskdomain.TargetPending},
		{SnapshotIndex: 17, Status: sendtaskdomain.TargetPending},
		{SnapshotIndex: 80, Status: sendtaskdomain.TargetSkippedDailyLimit},
		{SnapshotIndex: -1, Status: sendtaskdomain.TargetPending},
	}
	if maximum := maximumSelectedSnapshotIndex(targets); maximum != 17 {
		t.Fatalf("maximum selected index=%d, want 17", maximum)
	}
}

func TestOrdinaryProcessingDeadlineStopsRemainingTargets(t *testing.T) {
	state := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{
		conversation("a", true), conversation("b", true),
	}, SortedIDs: []string{"a", "b"}}
	browser := &fakeBrowser{snapshot: state, runtime: state, fail: map[string]bool{}, locateDelay: 30 * time.Millisecond}
	repository := &memoryRuns{runs: make(map[string]sendtaskdomain.Run)}
	allowance := fakeAllowances{result: subscriptiondomain.Allowance{Limit: 30, Selected: 2, UsedAfter: 2}}
	service := New(func() Browser { return browser }, automationapp.NewCoordinator(), fakeCredentials{}, repository, fakeScreenshots{}, fakeCredentialRecorder{}, allowance)
	service.processingLimit = func(int) time.Duration { return 5 * time.Millisecond }
	finished, err := service.Execute(sendtaskdomain.ExecutionRequest{OwnerID: "owner", DouyinUID: "uid", Source: "test", MessageText: "hello", Timezone: "Asia/Shanghai"})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != sendtaskdomain.RunAborted || len(finished.Errors) == 0 || finished.Errors[len(finished.Errors)-1].Code != "processing_timeout" {
		t.Fatalf("processing deadline was not persisted: %+v", finished)
	}
	if finished.Targets[1].Status != sendtaskdomain.TargetTaskTimeout {
		t.Fatalf("remaining target status=%s", finished.Targets[1].Status)
	}
}

func TestActualTimeIsRenderedImmediatelyBeforeSend(t *testing.T) {
	state := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true)}, SortedIDs: []string{"a"}}
	browser := &fakeBrowser{snapshot: state, runtime: state, fail: map[string]bool{}, sendFail: map[string]error{}}
	service := newTestService(browser, &memoryRuns{runs: make(map[string]sendtaskdomain.Run)})
	_, err := service.Execute(sendtaskdomain.ExecutionRequest{OwnerID: "owner", DouyinUID: "uid", Source: "scheduled", MessageText: "hello", MessageTimeFormat: "full", Timezone: "Asia/Shanghai"})
	if err != nil {
		t.Fatal(err)
	}
	if len(browser.sent) != 1 || !regexp.MustCompile(`^hello\n\d{4}-\d{2}-\d{2} \d{2}:\d{2}$`).MatchString(browser.sent[0]) {
		t.Fatalf("actual time was not appended: %q", browser.sent)
	}
}

func TestCompactActualTimeUsesChineseMonthAndDay(t *testing.T) {
	state := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true)}, SortedIDs: []string{"a"}}
	browser := &fakeBrowser{snapshot: state, runtime: state, fail: map[string]bool{}, sendFail: map[string]error{}}
	service := newTestService(browser, &memoryRuns{runs: make(map[string]sendtaskdomain.Run)})
	_, err := service.Execute(sendtaskdomain.ExecutionRequest{OwnerID: "owner", DouyinUID: "uid", Source: "scheduled", MessageText: "hello", MessageTimeFormat: "compact", Timezone: "Asia/Shanghai"})
	if err != nil {
		t.Fatal(err)
	}
	if len(browser.sent) != 1 || !regexp.MustCompile(`^hello\n\d{1,2}月\d{1,2}日 \d{2}:\d{2}$`).MatchString(browser.sent[0]) {
		t.Fatalf("compact actual time was not appended: %q", browser.sent)
	}
}

func TestPublicRunDoesNotExposeConversationIdentifiers(t *testing.T) {
	run := sendtaskdomain.Run{Targets: []sendtaskdomain.Target{{
		ConversationID: "internal-conversation-id",
		ShortID:        "internal-short-id",
		DisplayName:    "好友备注",
	}}}
	data, err := json.Marshal(publicRun(run))
	if err != nil {
		t.Fatal(err)
	}
	response := string(data)
	if strings.Contains(response, "conversation_id") || strings.Contains(response, "short_id") ||
		strings.Contains(response, "internal-conversation-id") || strings.Contains(response, "internal-short-id") {
		t.Fatalf("public response exposed an internal conversation identifier: %s", response)
	}
	if !strings.Contains(response, "好友备注") {
		t.Fatalf("public response lost the visible conversation name: %s", response)
	}
}

func TestRenderedNameIsRecordedAfterConversationIsOpened(t *testing.T) {
	snapshot := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true)}, SortedIDs: []string{"a"}}
	runtimeConversation := conversation("a", true)
	runtimeConversation.Name = "页面好友备注"
	runtime := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{runtimeConversation}, SortedIDs: []string{"a"}}
	browser := &fakeBrowser{snapshot: snapshot, runtime: runtime, fail: map[string]bool{}}
	service := newTestService(browser, &memoryRuns{runs: make(map[string]sendtaskdomain.Run)})
	started, err := service.StartDryRun("owner", "uid")
	if err != nil {
		t.Fatal(err)
	}
	finished := waitFinished(t, service, "owner", started.ID)
	if len(finished.Targets) != 1 || finished.Targets[0].DisplayName != "页面好友备注" {
		t.Fatalf("rendered name was not retained: %+v", finished.Targets)
	}
}

func TestSelectedModeZeroTargetsDoesNotFallbackToPinned(t *testing.T) {
	snapshot := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true)}, SortedIDs: []string{"a"}}
	browser := &fakeBrowser{snapshot: snapshot, runtime: snapshot, fail: map[string]bool{}}
	repository := &memoryRuns{runs: make(map[string]sendtaskdomain.Run)}
	service := newTestService(browser, repository)
	run := sendtaskdomain.Run{ID: "run-empty-selected", OwnerID: "owner", DouyinUID: "uid", Mode: "send", Source: "test", Status: sendtaskdomain.RunCreated, CreatedAt: time.Now().UTC()}
	finished := service.RunPrepared(run, []byte("{}"), sendtaskdomain.ExecutionRequest{
		OwnerID:         "owner",
		DouyinUID:       "uid",
		Source:          "test",
		MessageText:     "hello",
		Timezone:        "Asia/Shanghai",
		TargetMode:      sendtaskdomain.TargetModeSelected,
		SelectedTargets: nil,
	})
	if finished.Status != sendtaskdomain.RunAborted || len(browser.sent) != 0 || len(finished.Errors) == 0 || finished.Errors[0].Code != "no_selected_targets" {
		t.Fatalf("expected aborted no_selected_targets without sending, got status=%s sent=%v errors=%+v", finished.Status, browser.sent, finished.Errors)
	}
}
