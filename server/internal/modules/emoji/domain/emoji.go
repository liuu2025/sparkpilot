package domain

import "time"

type Emoji struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	ImageURL  string     `json:"image_url,omitempty"`
	ImagePath string     `json:"-"`
	SourceURL string     `json:"-"`
	Enabled   bool       `json:"enabled"`
	Available bool       `json:"available"`
	Duplicate bool       `json:"duplicate"`
	SortOrder int        `json:"sort_order"`
	SyncedAt  *time.Time `json:"synced_at,omitempty"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type SyncState struct {
	Status       string     `json:"status"` // idle | syncing | succeeded | failed
	Error        string     `json:"error,omitempty"`
	DouyinUID    string     `json:"douyin_uid,omitempty"`
	SyncedCount  int        `json:"synced_count"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	LastSyncedAt *time.Time `json:"last_synced_at,omitempty"`
}

type SyncAccountOption struct {
	DouyinUID    string `json:"douyin_uid"`
	Nickname     string `json:"nickname"`
	OwnerAccount string `json:"owner_platform_account"`
}

type SyncedEmoji struct {
	Name      string
	ImagePath string
	SourceURL string
	Duplicate bool
	SortOrder int
}

type UpdateEmojiInput struct {
	Enabled   *bool `json:"enabled"`
	SortOrder *int  `json:"sort_order"`
}

// UsabilityStatus indicates whether an emoji can be selected or sent.
// Empty string means usable.
const (
	ReasonNotFound    = "emoji_not_found"
	ReasonDisabled    = "emoji_disabled"
	ReasonUnavailable = "emoji_unavailable"
)
