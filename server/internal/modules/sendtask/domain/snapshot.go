package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"
)

const (
	TargetModePinned   = "pinned"
	TargetModeSelected = "selected"

	ContentModeDefault = "default"
	ContentModeText    = "text"
	ContentModeEmoji   = "emoji"

	SnapshotSyncIdle      = "idle"
	SnapshotSyncSyncing   = "syncing"
	SnapshotSyncSucceeded = "succeeded"
	SnapshotSyncFailed    = "failed"
)

type SnapshotItem struct {
	ItemKey           string    `json:"item_key"`
	ConversationID    string    `json:"-"`
	ShortID           string    `json:"-"`
	ConversationType  int       `json:"conversation_type"`
	DisplayName       string    `json:"display_name"`
	MemberCount       *int      `json:"member_count,omitempty"`
	Pinned            bool      `json:"pinned"`
	LastSortedIndex   int       `json:"last_sorted_index"`
	PresentInLastSync bool      `json:"present_in_last_sync"`
	Selected          bool      `json:"selected"`
	ContentMode       string    `json:"content_mode"`
	MessageText       string    `json:"message_text,omitempty"`
	MessageTimeFormat string    `json:"message_time_format,omitempty"`
	EmojiName         string    `json:"emoji_name,omitempty"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type SnapshotTargetContentItem struct {
	ItemKey           string `json:"item_key"`
	ContentMode       string `json:"content_mode"`
	MessageText       string `json:"message_text"`
	MessageTimeFormat string `json:"message_time_format"`
	EmojiName         string `json:"emoji_name"`
}

type SnapshotTargetsContentUpdate struct {
	Updates []SnapshotTargetContentItem `json:"updates"`
}

type ConversationSnapshot struct {
	BindingID      int64          `json:"-"`
	DouyinUID      string         `json:"douyin_uid,omitempty"`
	TargetMode     string         `json:"target_mode"`
	SyncStatus     string         `json:"sync_status"`
	SyncError      string         `json:"sync_error,omitempty"`
	TotalConvCount int            `json:"total_conv_count"`
	SortedCount    int            `json:"sorted_count"`
	DirectCount    int            `json:"direct_count"`
	GroupCount     int            `json:"group_count"`
	PinnedCount    int            `json:"pinned_count"`
	SelectedCount  int            `json:"selected_count"`
	SyncComplete   bool           `json:"sync_complete"`
	SyncElapsedMS  int64          `json:"sync_elapsed_ms"`
	SyncStartedAt  *time.Time     `json:"sync_started_at,omitempty"`
	SyncedAt       *time.Time     `json:"synced_at,omitempty"`
	UpdatedAt      *time.Time     `json:"updated_at,omitempty"`
	Items          []SnapshotItem `json:"items"`
}

type SnapshotSelectionUpdate struct {
	TargetMode   string   `json:"target_mode"`
	SelectedKeys []string `json:"selected_keys"`
}

type SyncedConversation struct {
	ConversationID   string
	ShortID          string
	ConversationType int
	DisplayName      string
	MemberCount      *int
	Pinned           bool
	SortedIndex      int
}

type SyncResult struct {
	TotalConvCount int
	SortedCount    int
	DirectCount    int
	GroupCount     int
	PinnedCount    int
	SyncComplete   bool
	SyncElapsedMS  int64
	Items          []SyncedConversation
}

// DeriveSnapshotItemKey returns a stable opaque identifier scoped to a binding
// so internal Douyin conversation IDs never leave the server.
func DeriveSnapshotItemKey(bindingID int64, conversationID string) string {
	sum := sha256.Sum256([]byte(strconv.FormatInt(bindingID, 10) + ":" + conversationID))
	return hex.EncodeToString(sum[:12])
}
