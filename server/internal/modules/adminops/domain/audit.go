package domain

import (
	"encoding/json"
	"time"
)

type AuditFilter struct {
	ActorAccount  string
	TargetAccount string
	Action        string
	CreatedFrom   *time.Time
	CreatedTo     *time.Time
	Limit         int
	Offset        int
}

type AuditRecord struct {
	ID                    int64           `json:"id"`
	ActorPlatformAccount  string          `json:"actor_platform_account"`
	Action                string          `json:"action"`
	TargetPlatformAccount string          `json:"target_platform_account,omitempty"`
	DouyinUID             string          `json:"douyin_uid,omitempty"`
	DouyinNickname        string          `json:"douyin_nickname,omitempty"`
	Details               json.RawMessage `json:"details,omitempty"`
	CreatedAt             time.Time       `json:"created_at"`
}

type AuditPage struct {
	Records []AuditRecord `json:"records"`
	Total   int           `json:"total"`
}
