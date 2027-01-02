package application

import (
	"context"
	"errors"
	"sparkpilot/server/internal/modules/automation/domain"
	"sync"
)

var (
	ErrRowIdentityUnavailable = errors.New("rendered row conversation id is not verified")
	ErrSendUnknown            = errors.New("message send result is unknown")
	ErrConversationChanged    = errors.New("current conversation changed before send")
	ErrTargetUnpinned         = errors.New("target was unpinned before send")
	ErrEmojiNotFound          = errors.New("official emoji not found in panel")
	ErrEmojiAmbiguous         = errors.New("official emoji name is ambiguous in panel")
	ErrEmojiMismatch          = errors.New("sent official emoji does not match target")
	ErrEmojiButtonMissing     = errors.New("official emoji button not found")
	ErrEmojiPanelTimeout      = errors.New("official emoji panel timed out")
)

// EmojiMismatchError wraps ErrEmojiMismatch with observed non-sensitive metadata.
type EmojiMismatchError struct {
	ExpectedName string
	ActualType   int
	ActualName   string
	Details      map[string]any
}

func (e *EmojiMismatchError) Error() string {
	return ErrEmojiMismatch.Error() + ": expected " + e.ExpectedName + ", got " + e.ActualName
}

func (e *EmojiMismatchError) Unwrap() error { return ErrEmojiMismatch }

// SendUnknownError wraps ErrSendUnknown with structured non-sensitive
// diagnostics describing what was observed after submitting a message.
type SendUnknownError struct {
	Reason  string
	Details map[string]any
}

func (e *SendUnknownError) Error() string {
	if e.Reason == "" {
		return ErrSendUnknown.Error()
	}
	return ErrSendUnknown.Error() + ": " + e.Reason
}

func (e *SendUnknownError) Unwrap() error { return ErrSendUnknown }

type Browser interface {
	Open(context.Context, []byte, string) error
	WaitReady(context.Context) (domain.PageState, error)
	State(context.Context) (domain.PageState, error)
	InspectCredential(context.Context) (domain.CredentialObservation, error)
	LocateAndOpen(context.Context, string, int) error
	SendText(context.Context, string, string) error
	Screenshot(context.Context) ([]byte, error)
	Close()
}

// DirectOpener switches the chat pane directly via the Douyin IM store without
// scrolling the virtualized conversation list.
type DirectOpener interface {
	DirectOpen(ctx context.Context, targetID string) error
}

// TargetSender sends to a conversation without enforcing Douyin's pinned flag
// when the caller is executing a user-selected snapshot target.
type TargetSender interface {
	SendTextUnpinned(ctx context.Context, targetID, text string) error
}

// EmojiLister reads the list of official emojis from Douyin's chat emoji panel.
type EmojiLister interface {
	ListOfficialEmojis(ctx context.Context) ([]domain.OfficialEmojiItem, error)
}

// EmojiSender sends an official emoji by exact display name.
type EmojiSender interface {
	SendEmoji(ctx context.Context, targetID, emojiName string) error
	SendEmojiUnpinned(ctx context.Context, targetID, emojiName string) error
}

// TargetWaiter waits only until every requested conversation ID is loaded in
// memory, or until full batch sync finishes.
type TargetWaiter interface {
	WaitForTargets(ctx context.Context, targetIDs []string, onProgress func(domain.PageState)) (domain.PageState, bool, error)
}

// SnapshotSyncer waits for full conversation list convergence and resolves
// missing direct-friend display names without scrolling the virtual list.
type SnapshotSyncer interface {
	SyncFullSnapshot(ctx context.Context, onProgress func(domain.PageState)) (domain.PageState, bool, error)
}

type BrowserFactory func() Browser

// Coordinator serializes every automated chat browser session in this process.
type Coordinator struct{ mu sync.Mutex }

func NewCoordinator() *Coordinator { return &Coordinator{} }
func (c *Coordinator) Lock()       { c.mu.Lock() }
func (c *Coordinator) Unlock()     { c.mu.Unlock() }
