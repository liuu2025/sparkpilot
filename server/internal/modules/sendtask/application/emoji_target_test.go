package application

import (
	"context"
	"sync"
	"testing"

	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sparkpilot/server/internal/modules/sendtask/domain"
)

type emojiFakeBrowser struct {
	fakeBrowser
	mu          sync.Mutex
	sentEmojis  []string
	emojiErrMap map[string]error
}

func (b *emojiFakeBrowser) DirectOpen(_ context.Context, id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.current = id
	return nil
}

func (b *emojiFakeBrowser) SendTextUnpinned(_ context.Context, targetID, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sentTargets = append(b.sentTargets, targetID)
	b.sent = append(b.sent, text)
	return nil
}

func (b *emojiFakeBrowser) SendEmoji(_ context.Context, targetID, emojiName string) error {
	return b.SendEmojiUnpinned(context.Background(), targetID, emojiName)
}

func (b *emojiFakeBrowser) SendEmojiUnpinned(_ context.Context, targetID, emojiName string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.emojiErrMap[targetID]; err != nil {
		return err
	}
	b.sentTargets = append(b.sentTargets, targetID)
	b.sentEmojis = append(b.sentEmojis, targetID+":"+emojiName)
	return nil
}

func (b *emojiFakeBrowser) WaitForTargets(_ context.Context, _ []string, _ func(automationdomain.PageState)) (automationdomain.PageState, bool, error) {
	return b.snapshot, true, nil
}

type fakeEmojiChecker struct {
	status map[string]string // "" means usable
}

func (c fakeEmojiChecker) CheckUsable(name string) (bool, string, error) {
	reason, ok := c.status[name]
	if !ok {
		return false, "emoji_not_found", nil
	}
	return reason == "", reason, nil
}

func TestPerTargetEmojiAndTextOverridesAndBlocking(t *testing.T) {
	oldInterval := postSendTargetInterval
	oldPaint := postSendScreenshotDelay
	postSendTargetInterval = 0
	postSendScreenshotDelay = 0
	defer func() {
		postSendTargetInterval = oldInterval
		postSendScreenshotDelay = oldPaint
	}()

	state := automationdomain.PageState{
		AccountUID: "uid",
		SortedIDs:  []string{"c1", "c2", "c3", "c4"},
		Conversations: []automationdomain.Conversation{
			{ID: "c1", Type: 1, Name: "跟随默认"},
			{ID: "c2", Type: 1, Name: "自定义文本"},
			{ID: "c3", Type: 1, Name: "停用表情"},
			{ID: "c4", Type: 1, Name: "面板缺失"},
		},
	}
	browser := &emojiFakeBrowser{
		fakeBrowser: fakeBrowser{
			snapshot: state,
			runtime:  state,
			fail:     map[string]bool{},
		},
		emojiErrMap: map[string]error{
			"c4": automationapp.ErrEmojiNotFound,
		},
	}

	svc := newTestService(browser, &memoryRuns{runs: make(map[string]domain.Run)})
	svc.SetEmojis(fakeEmojiChecker{
		status: map[string]string{
			"比心":  "",
			"打铁花": "emoji_disabled",
			"老表情": "",
		},
	})

	req := domain.ExecutionRequest{
		OwnerID:            "owner",
		DouyinUID:          "uid",
		Source:             "test",
		DefaultContentType: "emoji",
		DefaultEmojiName:   "比心",
		Timezone:           "Asia/Shanghai",
		TargetMode:         domain.TargetModeSelected,
		SelectedTargets: []domain.ExecutionTarget{
			{ConversationID: "c1", ConversationType: 1, DisplayName: "跟随默认", ContentMode: domain.ContentModeDefault},
			{ConversationID: "c2", ConversationType: 1, DisplayName: "自定义文本", ContentMode: domain.ContentModeText, MessageText: "早安", MessageTimeFormat: "none"},
			{ConversationID: "c3", ConversationType: 1, DisplayName: "停用表情", ContentMode: domain.ContentModeEmoji, EmojiName: "打铁花"},
			{ConversationID: "c4", ConversationType: 1, DisplayName: "面板缺失", ContentMode: domain.ContentModeEmoji, EmojiName: "老表情"},
		},
	}

	run, err := svc.Execute(req)
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if run.VerifiedCount != 2 || run.FailedCount != 2 {
		t.Fatalf("expected 2 verified and 2 failed, got verified=%d failed=%d", run.VerifiedCount, run.FailedCount)
	}
	if len(browser.sentEmojis) != 1 || browser.sentEmojis[0] != "c1:比心" {
		t.Fatalf("unexpected sent emojis: %+v", browser.sentEmojis)
	}
	if len(browser.sent) != 1 || browser.sent[0] != "早安" {
		t.Fatalf("unexpected sent texts: %+v", browser.sent)
	}
	if run.Targets[2].Status != domain.TargetSendFailed || len(run.Targets[2].Errors) == 0 || run.Targets[2].Errors[0].Code != "emoji_disabled" {
		t.Fatalf("expected c3 emoji_disabled, got status=%s errors=%+v", run.Targets[2].Status, run.Targets[2].Errors)
	}
	if run.Targets[3].Status != domain.TargetSendFailed || len(run.Targets[3].Errors) == 0 || run.Targets[3].Errors[0].Code != "emoji_not_found" {
		t.Fatalf("expected c4 emoji_not_found, got status=%s errors=%+v", run.Targets[3].Status, run.Targets[3].Errors)
	}
}
