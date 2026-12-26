package domain

import (
	subscriptiondomain "sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

type User struct {
	ID          string `json:"id"`
	Account     string `json:"account"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	LifecycleNo int    `json:"lifecycle_no"`
}

type UserFilter struct {
	Query  string
	Role   string
	Status string
	Limit  int
	Offset int
}

type AdminUser struct {
	Account            string                     `json:"account"`
	Role               string                     `json:"role"`
	Status             string                     `json:"status"`
	CreatedAt          time.Time                  `json:"created_at"`
	DisabledAt         *time.Time                 `json:"disabled_at,omitempty"`
	DisabledReason     string                     `json:"disabled_reason,omitempty"`
	CancelledAt        *time.Time                 `json:"cancelled_at,omitempty"`
	LifecycleNo        int                        `json:"lifecycle_no"`
	DouyinAccountCount int                        `json:"douyin_account_count"`
	PermanentQuota     int                        `json:"permanent_quota_remaining"`
	Subscription       subscriptiondomain.Summary `json:"subscription"`
}

type UserPage struct {
	Users []AdminUser `json:"users"`
	Total int         `json:"total"`
}
type Credential struct {
	User       User   `json:"user"`
	Salt       string `json:"salt"`
	Hash       string `json:"password_hash"`
	AuthMethod string `json:"auth_method,omitempty"`
}
