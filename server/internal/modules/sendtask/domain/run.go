package domain

import "time"

type ExecutionTarget struct {
	ConversationID    string `json:"conversation_id"`
	ShortID           string `json:"short_id,omitempty"`
	ConversationType  int    `json:"conversation_type"`
	DisplayName       string `json:"display_name,omitempty"`
	ContentMode       string `json:"content_mode,omitempty"`
	MessageText       string `json:"message_text,omitempty"`
	MessageTimeFormat string `json:"message_time_format,omitempty"`
	EmojiName         string `json:"emoji_name,omitempty"`
}

type ExecutionRequest struct {
	OwnerID            string
	DouyinUID          string
	Source             string
	MessageText        string
	IncludeRealTime    bool
	MessageTimeFormat  string
	DefaultContentType string
	DefaultEmojiName   string
	Timezone           string
	TargetMode         string
	SelectedTargets    []ExecutionTarget
}

type RunStatus string

const (
	RunCreated             RunStatus = "created"
	RunInitializing        RunStatus = "initializing"
	RunFastScan            RunStatus = "running_fast_scan"
	RunPreciseFallback     RunStatus = "running_precise_fallback"
	RunRecovering          RunStatus = "recovering"
	RunCompleted           RunStatus = "completed"
	RunCompletedWithErrors RunStatus = "completed_with_errors"
	RunAborted             RunStatus = "aborted"
)

type TargetStatus string

const (
	TargetPending              TargetStatus = "pending"
	TargetLocating             TargetStatus = "locating"
	TargetOpened               TargetStatus = "opened"
	TargetDryRunVerified       TargetStatus = "dry_run_verified"
	TargetRetryPending         TargetStatus = "retry_pending"
	TargetUnpinned             TargetStatus = "target_unpinned"
	TargetConversationMissing  TargetStatus = "conversation_missing"
	TargetLocateFailed         TargetStatus = "locate_failed"
	TargetLocateTimeout        TargetStatus = "locate_timeout"
	TargetConversationMismatch TargetStatus = "conversation_mismatch"
	TargetSending              TargetStatus = "sending"
	TargetSent                 TargetStatus = "sent"
	TargetSendFailed           TargetStatus = "send_failed"
	TargetSendUnknown          TargetStatus = "send_unknown"
	TargetSkippedDailyLimit    TargetStatus = "skipped_daily_limit"
	TargetTaskTimeout          TargetStatus = "task_timeout"
	TargetAccountCancelled     TargetStatus = "account_management_ended"
)

func (s TargetStatus) Terminal() bool {
	switch s {
	case TargetDryRunVerified, TargetUnpinned, TargetConversationMissing, TargetLocateFailed,
		TargetLocateTimeout, TargetConversationMismatch, TargetSent, TargetSendFailed, TargetSendUnknown,
		TargetSkippedDailyLimit, TargetTaskTimeout, TargetAccountCancelled:
		return true
	default:
		return false
	}
}

type Phase string

const (
	PhaseInitialization Phase = "initialization"
	PhaseSnapshot       Phase = "snapshot"
	PhaseLocate         Phase = "locate"
	PhaseOpen           Phase = "open"
	PhaseVerify         Phase = "verify"
	PhaseInput          Phase = "input"
	PhaseSend           Phase = "send"
	PhaseConfirm        Phase = "confirm"
	PhaseCleanup        Phase = "cleanup"
	PhaseRecovery       Phase = "recovery"
)

type ErrorRecord struct {
	Code          string         `json:"code"`
	Message       string         `json:"message"`
	Phase         Phase          `json:"phase"`
	Retryable     bool           `json:"retryable"`
	OccurredAt    time.Time      `json:"occurred_at"`
	ScreenshotURL string         `json:"screenshot_url,omitempty"`
	Details       map[string]any `json:"details,omitempty"`
}

type RunTiming struct {
	BrowserLaunchElapsedMS  int64 `json:"browser_launch_elapsed_ms,omitempty"`
	PageReadyElapsedMS      int64 `json:"page_ready_elapsed_ms,omitempty"`
	InitializationElapsedMS int64 `json:"initialization_elapsed_ms,omitempty"`
	SnapshotElapsedMS       int64 `json:"snapshot_elapsed_ms,omitempty"`
	ProcessingElapsedMS     int64 `json:"processing_elapsed_ms,omitempty"`
	ProcessingTimeoutMS     int64 `json:"processing_timeout_ms,omitempty"`
	TotalElapsedMS          int64 `json:"total_elapsed_ms,omitempty"`
	SnapshotConvCount       int   `json:"snapshot_conv_count,omitempty"`
	SnapshotSortedCount     int   `json:"snapshot_sorted_count,omitempty"`
	SnapshotPinnedCount     int   `json:"snapshot_pinned_count,omitempty"`
}

type TargetTiming struct {
	FirstAttemptAt  *time.Time `json:"first_attempt_at,omitempty"`
	LocateElapsedMS int64      `json:"locate_elapsed_ms,omitempty"`
	VerifyElapsedMS int64      `json:"verify_elapsed_ms,omitempty"`
	SendElapsedMS   int64      `json:"send_elapsed_ms,omitempty"`
	TotalElapsedMS  int64      `json:"total_elapsed_ms,omitempty"`
}

type Target struct {
	ConversationID    string        `json:"conversation_id,omitempty"`
	ShortID           string        `json:"short_id,omitempty"`
	ConversationType  int           `json:"conversation_type"`
	DisplayName       string        `json:"display_name,omitempty"`
	LocateMethod      string        `json:"locate_method,omitempty"`
	ContentKind       string        `json:"content_kind,omitempty"`
	ContentSummary    string        `json:"content_summary,omitempty"`
	SnapshotIndex     int           `json:"snapshot_index"`
	SnapshotCreatedAt time.Time     `json:"snapshot_created_at"`
	Status            TargetStatus  `json:"status"`
	FastScanSeen      bool          `json:"fast_scan_seen"`
	LocateAttempts    int           `json:"locate_attempts"`
	SendAttempts      int           `json:"send_attempts"`
	AttemptedAt       *time.Time    `json:"attempted_at,omitempty"`
	SentAt            *time.Time    `json:"sent_at,omitempty"`
	FailedAt          *time.Time    `json:"failed_at,omitempty"`
	ScreenshotURL     string        `json:"screenshot_url,omitempty"`
	UpdatedAt         time.Time     `json:"updated_at"`
	Errors            []ErrorRecord `json:"errors,omitempty"`
	Timing            TargetTiming  `json:"timing"`
}

type Run struct {
	ID                      string        `json:"id"`
	DisplayID               string        `json:"display_id,omitempty"`
	OwnerID                 string        `json:"owner_id"`
	OwnerAccount            string        `json:"owner_platform_account,omitempty"`
	OwnerState              string        `json:"owner_state,omitempty"`
	AccountDouyinID         string        `json:"account_douyin_id,omitempty"`
	MethodCounts            MethodCounts  `json:"method_counts"`
	MethodCountsSaved       bool          `json:"method_counts_saved,omitempty"`
	BindingID               int64         `json:"binding_id,omitempty"`
	OwnerLifecycleNo        int           `json:"owner_lifecycle_no,omitempty"`
	DouyinUID               string        `json:"douyin_uid"`
	AccountNickname         string        `json:"account_nickname,omitempty"`
	Mode                    string        `json:"mode"`
	Source                  string        `json:"source"`
	Status                  RunStatus     `json:"status"`
	CreatedAt               time.Time     `json:"created_at"`
	StartedAt               *time.Time    `json:"started_at,omitempty"`
	FinishedAt              *time.Time    `json:"finished_at,omitempty"`
	SnapshotTargetCount     int           `json:"snapshot_target_count"`
	SelectedTargetCount     int           `json:"selected_target_count"`
	SkippedDailyLimitCount  int           `json:"skipped_daily_limit_count"`
	DailyTargetLimit        *int          `json:"daily_target_limit,omitempty"`
	DailyTargetsUsedBefore  int           `json:"daily_targets_used_before"`
	DailyTargetsUsedAfter   int           `json:"daily_targets_used_after"`
	LimitMessage            string        `json:"limit_message,omitempty"`
	VerifiedCount           int           `json:"verified_count"`
	FailedCount             int           `json:"failed_count"`
	UnknownCount            int           `json:"unknown_count"`
	PendingCount            int           `json:"pending_count"`
	IgnoredAddedPinnedCount int           `json:"ignored_added_pinned_count"`
	GlobalRecoveryAttempts  int           `json:"global_recovery_attempts"`
	WorkerRestartAttempts   int           `json:"worker_restart_attempts"`
	CurrentPhase            Phase         `json:"current_phase,omitempty"`
	CurrentTargetIndex      *int          `json:"current_target_index,omitempty"`
	LastProgressAt          *time.Time    `json:"last_progress_at,omitempty"`
	Timing                  RunTiming     `json:"timing"`
	Errors                  []ErrorRecord `json:"errors,omitempty"`
	Targets                 []Target      `json:"targets"`
}

type RunFilter struct {
	Query        string
	Method       string
	HasFailures  bool
	OwnerAccount string
	DouyinUID    string
	Status       string
	Source       string
	CreatedFrom  *time.Time
	CreatedTo    *time.Time
	Limit        int
	Offset       int
}

type RunPage struct {
	Runs  []Run `json:"runs"`
	Total int   `json:"total"`
}
