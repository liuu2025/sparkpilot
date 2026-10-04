package domain

import "time"

const DailyTargetLimit = 30

type Offer struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	ValidityType   string     `json:"validity_type"`
	DurationDays   *int       `json:"duration_days,omitempty"`
	FixedExpiresAt *time.Time `json:"fixed_expires_at,omitempty"`
	ClaimStartAt   time.Time  `json:"claim_start_at"`
	ClaimEndAt     time.Time  `json:"claim_end_at"`
	Claimed        bool       `json:"claimed"`
}

type Entitlement struct {
	ID              int64     `json:"id"`
	Source          string    `json:"source"`
	OfferID         string    `json:"offer_id,omitempty"`
	ValidityType    string    `json:"validity_type"`
	DurationDays    *int      `json:"duration_days,omitempty"`
	StartsAt        time.Time `json:"starts_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	CurrentlyActive bool      `json:"currently_active"`
}

type Status struct {
	Unlimited        bool          `json:"unlimited"`
	Active           bool          `json:"active"`
	DailyTargetLimit *int          `json:"daily_target_limit,omitempty"`
	ActiveUntil      *time.Time    `json:"active_until,omitempty"`
	Entitlements     []Entitlement `json:"entitlements"`
}

type Summary struct {
	State         string     `json:"state"`
	ActiveUntil   *time.Time `json:"active_until,omitempty"`
	NextStartsAt  *time.Time `json:"next_starts_at,omitempty"`
	LastExpiredAt *time.Time `json:"last_expired_at,omitempty"`
}

type CreateOffer struct {
	Name           string
	ValidityType   string
	DurationDays   *int
	FixedExpiresAt *time.Time
	ClaimStartAt   time.Time
	ClaimEndAt     time.Time
	TargetAccount  string
}

type DirectGrant struct {
	TargetAccount  string
	ValidityType   string
	DurationDays   *int
	FixedExpiresAt *time.Time
}

type Allowance struct {
	Unlimited  bool
	Limit      int
	UsedBefore int
	Selected   int
	UsedAfter  int
}
