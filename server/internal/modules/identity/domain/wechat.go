package domain

import "time"

type VerificationPurpose string

const (
	PurposeLogin         VerificationPurpose = "login"
	PurposeCancelAccount VerificationPurpose = "cancel_account"
)

type VerificationAttempt struct {
	ID          string              `json:"id"`
	Purpose     VerificationPurpose `json:"purpose"`
	Code        string              `json:"code"`
	Status      string              `json:"status"`
	ExpiresAt   time.Time           `json:"expires_at"`
	PollAfterMS int                 `json:"poll_after_ms"`
	User        *User               `json:"user,omitempty"`
	Registered  bool                `json:"registered,omitempty"`
	Message     string              `json:"message,omitempty"`
}

type HubCode struct {
	Code          string
	PollToken     string
	Project       string
	ProjectName   string
	ExpireSeconds int
}

type HubCheck struct {
	Verified    bool
	Subject     string
	Project     string
	ProjectName string
	Status      string
	ErrorType   string
}
