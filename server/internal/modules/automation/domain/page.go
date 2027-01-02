package domain

import "time"

type Conversation struct {
	ID          string `json:"conversation_id"`
	ShortID     string `json:"short_id,omitempty"`
	Type        int    `json:"conversation_type"`
	Pinned      bool   `json:"pinned"`
	Name        string `json:"display_name,omitempty"`
	MemberCount *int   `json:"member_count,omitempty"`
	SecUID      string `json:"sec_uid,omitempty"`
}

type PageState struct {
	AccountUID    string         `json:"account_uid"`
	Conversations []Conversation `json:"conversations"`
	SortedIDs     []string       `json:"sorted_ids"`
	CurrentID     string         `json:"current_id,omitempty"`
	Loading       bool           `json:"loading"`
}

type OfficialEmojiItem struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Duplicate bool   `json:"duplicate,omitempty"`
}

type CredentialObservation struct {
	UID                 string `json:"uid"`
	SDKReady            bool   `json:"sdk_ready"`
	LoginPanelVisible   bool   `json:"login_panel_visible"`
	VerificationVisible bool   `json:"verification_visible"`
	CaptchaVisible      bool   `json:"captcha_visible"`
	SkeletonVisible     bool   `json:"skeleton_visible"`
}

type CredentialResult struct {
	Status        string                `json:"status"`
	CheckedAt     time.Time             `json:"checked_at"`
	LastValidAt   *time.Time            `json:"last_valid_at,omitempty"`
	Message       string                `json:"message"`
	ScreenshotURL string                `json:"screenshot_url,omitempty"`
	Signals       CredentialObservation `json:"-"`
}
