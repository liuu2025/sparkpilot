package domain

import (
	"context"
	subscriptiondomain "sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

type ownerKey struct{}
type loginSessionKey struct{}
type expectedUIDKey struct{}

func WithExpectedUID(ctx context.Context, uid string) context.Context {
	return context.WithValue(ctx, expectedUIDKey{}, uid)
}
func ExpectedUID(ctx context.Context) string {
	uid, _ := ctx.Value(expectedUIDKey{}).(string)
	return uid
}

func WithOwner(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ownerKey{}, id)
}
func Owner(ctx context.Context) string { id, _ := ctx.Value(ownerKey{}).(string); return id }

func WithLoginSession(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, loginSessionKey{}, id)
}
func LoginSession(ctx context.Context) string {
	id, _ := ctx.Value(loginSessionKey{}).(string)
	return id
}

type Status string

const (
	Starting            Status = "starting"
	WaitingQR           Status = "waiting_qr"
	WaitingVerification Status = "waiting_verification"
	WaitingSMS          Status = "waiting_sms"
	Identifying         Status = "identifying"
	VerifyingStorage    Status = "verifying_storage"
	LoggedIn            Status = "logged_in"
	Failed              Status = "failed"
	Cancelled           Status = "cancelled"
	Expired             Status = "expired"
)

func (s Status) Terminal() bool {
	return s == LoggedIn || s == Failed || s == Cancelled || s == Expired
}

// UID is the account key. DouyinID and Nickname are display attributes.
type Identity struct {
	UID      string `json:"uid"`
	DouyinID string `json:"douyin_id"`
	Nickname string `json:"nickname"`
}

func (i Identity) Ready() bool { return i.UID != "" && i.DouyinID != "" && i.Nickname != "" }

type Account struct {
	LoginMaintenance        *LoginMaintenance `json:"login_maintenance,omitempty"`
	Identity                Identity          `json:"identity"`
	AutomaticSendingEnabled bool              `json:"automatic_sending_enabled"`
	Credential              CredentialState   `json:"credential"`
}

type AccountFilter struct {
	Query            string
	OwnerAccount     string
	CredentialStatus string
	Automatic        *bool
	Limit            int
	Offset           int
}

type AdminAccount struct {
	LoginMaintenance        *LoginMaintenance          `json:"login_maintenance,omitempty"`
	OwnerID                 string                     `json:"-"`
	OwnerStatus             string                     `json:"owner_status"`
	OwnerLifecycleNo        int                        `json:"owner_lifecycle_no"`
	Identity                Identity                   `json:"identity"`
	OwnerPlatformAccount    string                     `json:"owner_platform_account"`
	AutomaticSendingEnabled bool                       `json:"automatic_sending_enabled"`
	Credential              CredentialState            `json:"credential"`
	ManagementOrder         int                        `json:"management_order"`
	CreatedAt               time.Time                  `json:"created_at"`
	Subscription            subscriptiondomain.Summary `json:"subscription"`
	Participation           Participation              `json:"participation"`
}

type Participation struct {
	Eligible       bool       `json:"eligible"`
	Reason         string     `json:"reason"`
	Message        string     `json:"message"`
	NextOccurrence *time.Time `json:"next_occurrence,omitempty"`
}

type AccountPage struct {
	Accounts []AdminAccount `json:"accounts"`
	Total    int            `json:"total"`
}

type BindingFilter struct {
	OwnerAccount string
	DouyinUID    string
	Limit        int
	Offset       int
}

type BindingRecord struct {
	ID                   int64      `json:"id"`
	Identity             Identity   `json:"identity"`
	OwnerPlatformAccount string     `json:"owner_platform_account"`
	OwnerLifecycleNo     int        `json:"owner_lifecycle_no"`
	StartedAt            time.Time  `json:"started_at"`
	EndedAt              *time.Time `json:"ended_at,omitempty"`
	EndReason            string     `json:"end_reason,omitempty"`
	Current              bool       `json:"current"`
}

type BindingPage struct {
	Bindings []BindingRecord `json:"bindings"`
	Total    int             `json:"total"`
}

type CredentialState struct {
	Status        string     `json:"status"`
	CheckedAt     *time.Time `json:"checked_at,omitempty"`
	LastValidAt   *time.Time `json:"last_valid_at,omitempty"`
	Message       string     `json:"message,omitempty"`
	ScreenshotURL string     `json:"screenshot_url,omitempty"`
}

type AutomationSettings struct {
	DouyinUID          string    `json:"douyin_uid"`
	MessageText        string    `json:"message_text"`
	IncludeRealTime    bool      `json:"include_real_time"`
	MessageTimeFormat  string    `json:"message_time_format"`
	DefaultContentType string    `json:"default_content_type"`
	DefaultEmojiName   string    `json:"default_emoji_name,omitempty"`
	ScheduleTimes      []string  `json:"schedule_times"`
	Timezone           string    `json:"timezone"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type Snapshot struct {
	ExpectedUID string       `json:"expected_uid,omitempty"`
	OwnerID     string       `json:"-"`
	ID          string       `json:"id"`
	Status      Status       `json:"status"`
	Identity    *Identity    `json:"identity,omitempty"`
	QRVersion   string       `json:"qr_version,omitempty"`
	Message     string       `json:"message,omitempty"`
	Error       *ErrorRecord `json:"error,omitempty"`
	RemoteURL   string       `json:"remote_url,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	ExpiresAt   *time.Time   `json:"expires_at,omitempty"`
}

type LoginAttemptFilter struct {
	OwnerAccount string
	Status       string
	CreatedFrom  *time.Time
	CreatedTo    *time.Time
	Limit        int
	Offset       int
}

type LoginAttemptRecord struct {
	ID                   string       `json:"id"`
	OwnerPlatformAccount string       `json:"owner_platform_account"`
	OwnerLifecycleNo     int          `json:"owner_lifecycle_no"`
	Status               Status       `json:"status"`
	Identity             *Identity    `json:"identity,omitempty"`
	Message              string       `json:"message,omitempty"`
	ResultType           string       `json:"result_type,omitempty"`
	Error                *ErrorRecord `json:"error,omitempty"`
	CreatedAt            time.Time    `json:"created_at"`
	UpdatedAt            time.Time    `json:"updated_at"`
	ExpiresAt            *time.Time   `json:"expires_at,omitempty"`
	FinishedAt           *time.Time   `json:"finished_at,omitempty"`
}

type LoginAttemptPage struct {
	Attempts []LoginAttemptRecord `json:"attempts"`
	Total    int                  `json:"total"`
}

type ErrorRecord struct {
	Code          string    `json:"code"`
	Phase         string    `json:"phase"`
	Message       string    `json:"message"`
	OccurredAt    time.Time `json:"occurred_at"`
	ScreenshotURL string    `json:"screenshot_url,omitempty"`
}

type Observation struct {
	Status              Status
	Identity            Identity
	QR                  []byte
	QRMarker            string
	Message             string
	SavePromptVisible   bool
	ChatReady           bool
	ConversationCount   int
	FirstConversationID string
}

type Action struct {
	Kind string `json:"kind"`
	Code string `json:"code,omitempty"`
}
