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
	ID                int64      `json:"id"`
	Source            string     `json:"source"`
	OfferID           string     `json:"offer_id,omitempty"`
	ValidityType      string     `json:"validity_type"`
	DurationDays      *int       `json:"duration_days,omitempty"`
	StartsAt          time.Time  `json:"starts_at"`
	ExpiresAt         time.Time  `json:"expires_at"`
	CurrentlyActive   bool       `json:"currently_active"`
	State             string     `json:"state,omitempty"`
	CreatedAt         *time.Time `json:"created_at,omitempty"`
	TerminatedAt      *time.Time `json:"terminated_at,omitempty"`
	TerminationReason string     `json:"termination_reason,omitempty"`
}

type EntitlementCounts struct {
	All        int `json:"all"`
	Active     int `json:"active"`
	Scheduled  int `json:"scheduled"`
	Expired    int `json:"expired"`
	Terminated int `json:"terminated"`
}

type EntitlementPage struct {
	Entitlements []Entitlement     `json:"entitlements"`
	Total        int               `json:"total"`
	Counts       EntitlementCounts `json:"counts"`
}

type EntitlementFilter struct {
	State  string
	Limit  int
	Offset int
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

type RedemptionCode struct {
	ID                  string     `json:"id"`
	MaskedCode          string     `json:"masked_code"`
	Code                string     `json:"code,omitempty"`
	DurationDays        int        `json:"duration_days"`
	Status              string     `json:"status"`
	CreatedAt           time.Time  `json:"created_at"`
	RedeemedAccount     string     `json:"redeemed_account,omitempty"`
	RedeemedLifecycleNo *int       `json:"redeemed_lifecycle_no,omitempty"`
	RedeemedAt          *time.Time `json:"redeemed_at,omitempty"`
	EntitlementID       *int64     `json:"entitlement_id,omitempty"`
	RevokedAt           *time.Time `json:"revoked_at,omitempty"`
}

type RedemptionCodePage struct {
	Codes []RedemptionCode `json:"codes"`
	Total int              `json:"total"`
}

type RedemptionCodeFilter struct {
	Status        string
	DurationDays  *int
	TargetAccount string
	CodeHash      string
	CreatedFrom   *time.Time
	CreatedTo     *time.Time
	Limit         int
	Offset        int
}

type GenerateRedemptionCodes struct {
	DurationDays int
	Count        int
}

type RedemptionResult struct {
	Entitlement     Entitlement `json:"entitlement"`
	AlreadyRedeemed bool        `json:"already_redeemed"`
}

type Allowance struct {
	Unlimited  bool
	Limit      int
	UsedBefore int
	Selected   int
	UsedAfter  int
}
