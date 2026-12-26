package domain

import (
	"regexp"
	"strings"
	"time"
)

const (
	TierFree   = "free"
	TierMember = "member"
	TierSVIP   = "svip"
	TierAdmin  = "admin"
)

var tierCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,31}$`)

type PlanTierPendingChange struct {
	DisplayName        string    `json:"display_name"`
	DailyTargetLimit   int       `json:"daily_target_limit"`
	DailyScheduledRuns int       `json:"daily_scheduled_runs"`
	MaxDouyinAccounts  int       `json:"max_douyin_accounts"`
	QueuePriority      int       `json:"queue_priority"`
	Enabled            bool      `json:"enabled"`
	SortOrder          int       `json:"sort_order"`
	EffectiveAt        time.Time `json:"effective_at"`
}

type PlanTierConfig struct {
	TierCode           string                 `json:"tier_code"`
	DisplayName        string                 `json:"display_name"`
	DailyTargetLimit   int                    `json:"daily_target_limit"`
	DailyScheduledRuns int                    `json:"daily_scheduled_runs"`
	MaxDouyinAccounts  int                    `json:"max_douyin_accounts"`
	QueuePriority      int                    `json:"queue_priority"`
	IsDefault          bool                   `json:"is_default"`
	Enabled            bool                   `json:"enabled"`
	SortOrder          int                    `json:"sort_order"`
	UsageCount         int                    `json:"usage_count,omitempty"`
	UpdatedAt          time.Time              `json:"updated_at"`
	PendingChange      *PlanTierPendingChange `json:"pending_change,omitempty"`
}

type PlanTierCreate struct {
	TierCode           string
	DisplayName        string
	DailyTargetLimit   int
	DailyScheduledRuns int
	MaxDouyinAccounts  int
	QueuePriority      int
	SortOrder          int
}

type PlanTierUpdate struct {
	DisplayName        string
	DailyTargetLimit   int
	DailyScheduledRuns int
	MaxDouyinAccounts  int
	QueuePriority      int
	Enabled            *bool
	SortOrder          *int
	EffectiveMode      string
}

func TierDisplayName(code string) string {
	switch code {
	case TierSVIP:
		return "超级会员"
	case TierMember:
		return "会员"
	case TierAdmin:
		return "管理员"
	default:
		return "免费版"
	}
}

func NormalizePaidTier(code string) (string, bool) {
	trimmed := strings.TrimSpace(strings.ToLower(code))
	if trimmed == "" {
		return TierMember, true
	}
	if trimmed == TierFree || trimmed == TierAdmin {
		return "", false
	}
	if !tierCodePattern.MatchString(trimmed) {
		return "", false
	}
	return trimmed, true
}

func IsValidTierConfigCode(code string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(code))
	return trimmed != TierAdmin && tierCodePattern.MatchString(trimmed)
}
