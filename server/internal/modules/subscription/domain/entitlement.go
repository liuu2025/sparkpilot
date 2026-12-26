package domain

import "time"

const LegacyDailyTargetLimit = 30

type Offer struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	TierCode       string     `json:"tier_code,omitempty"`
	ValidityType   string     `json:"validity_type"`
	DurationDays   *int       `json:"duration_days,omitempty"`
	FixedExpiresAt *time.Time `json:"fixed_expires_at,omitempty"`
	ClaimStartAt   time.Time  `json:"claim_start_at"`
	ClaimEndAt     time.Time  `json:"claim_end_at"`
	Claimed        bool       `json:"claimed"`
}

type AdminOffer struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	ValidityType       string     `json:"validity_type"`
	DurationDays       *int       `json:"duration_days,omitempty"`
	FixedExpiresAt     *time.Time `json:"fixed_expires_at,omitempty"`
	ClaimStartAt       time.Time  `json:"claim_start_at"`
	ClaimEndAt         time.Time  `json:"claim_end_at"`
	TargetAccount      string     `json:"target_account,omitempty"`
	Active             bool       `json:"active"`
	State              string     `json:"state"`
	ClaimCount         int        `json:"claim_count"`
	CreatedByAccount   string     `json:"created_by_account"`
	CreatedAt          time.Time  `json:"created_at"`
	WithdrawnAt        *time.Time `json:"withdrawn_at,omitempty"`
	WithdrawnByAccount string     `json:"withdrawn_by_account,omitempty"`
	WithdrawalReason   string     `json:"withdrawal_reason,omitempty"`
}

type AdminOfferPage struct {
	Offers []AdminOffer `json:"offers"`
	Total  int          `json:"total"`
}

type AdminOfferFilter struct {
	Query         string
	Status        string
	TargetAccount string
	Limit         int
	Offset        int
}

type OfferClaim struct {
	Entitlement
	PlatformAccount string `json:"platform_account"`
	LifecycleNo     int    `json:"lifecycle_no"`
}

type OfferClaimPage struct {
	Claims []OfferClaim `json:"claims"`
	Total  int          `json:"total"`
}

type OfferClaimFilter struct {
	Query  string
	State  string
	Limit  int
	Offset int
}

type AdminEntitlement struct {
	Entitlement
	PlatformAccount  string `json:"platform_account"`
	LifecycleNo      int    `json:"lifecycle_no"`
	OfferName        string `json:"offer_name,omitempty"`
	GrantedByAccount string `json:"granted_by_account,omitempty"`
}

type AdminEntitlementPage struct {
	Entitlements []AdminEntitlement `json:"entitlements"`
	Total        int                `json:"total"`
}

type AdminEntitlementFilter struct {
	Query  string
	Source string
	State  string
	Limit  int
	Offset int
}

type Entitlement struct {
	ID                int64      `json:"id"`
	Source            string     `json:"source"`
	TierCode          string     `json:"tier_code,omitempty"`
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
	Unlimited          bool             `json:"unlimited"`
	Active             bool             `json:"active"`
	TierCode           string           `json:"tier_code"`
	TierName           string           `json:"tier_name"`
	TierLimits         PlanTierConfig   `json:"tier_limits"`
	Tiers              []PlanTierConfig `json:"tiers,omitempty"`
	DailyTargetLimit   *int             `json:"daily_target_limit,omitempty"`
	ActiveUntil        *time.Time       `json:"active_until,omitempty"`
	Entitlements       []Entitlement    `json:"entitlements"`
	LongTermAuthorized bool             `json:"long_term_authorized"`
	Quota              QuotaStatus      `json:"quota"`
}

type QuotaStatus struct {
	Model              string     `json:"model"`
	DailyLimit         int        `json:"daily_limit"`
	DailyUsed          int        `json:"daily_used"`
	DailyRemaining     int        `json:"daily_remaining"`
	PermanentRemaining int        `json:"permanent_remaining"`
	NextDailyLimit     *int       `json:"next_daily_limit,omitempty"`
	NextEffectiveAt    *time.Time `json:"next_effective_at,omitempty"`
}

type QuotaLedgerEntry struct {
	ID              int64     `json:"id"`
	ChangeType      string    `json:"change_type"`
	Delta           int       `json:"delta"`
	BalanceBefore   int       `json:"balance_before"`
	BalanceAfter    int       `json:"balance_after"`
	RunID           string    `json:"run_id,omitempty"`
	DouyinUID       string    `json:"douyin_uid,omitempty"`
	PlatformAccount string    `json:"platform_account,omitempty"`
	GrantBatchID    string    `json:"grant_batch_id,omitempty"`
	Note            string    `json:"note,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

type QuotaLedgerPage struct {
	Entries []QuotaLedgerEntry `json:"entries"`
	Total   int                `json:"total"`
}
type AdminQuotaLedgerFilter struct {
	TargetAccount string
	GrantScope    string
	Limit         int
	Offset        int
}
type QuotaGrant struct {
	TargetAccount string
	Amount        int
	Note          string
}
type BulkQuotaGrant struct {
	RequestID string
	Amount    int
	Note      string
}
type DailyQuotaSetting struct {
	DailyLimit  int       `json:"daily_limit"`
	EffectiveAt time.Time `json:"effective_at"`
	CreatedAt   time.Time `json:"created_at"`
}

type LongTermAuthorization struct {
	ID               int64      `json:"id"`
	PlatformAccount  string     `json:"platform_account"`
	LifecycleNo      int        `json:"lifecycle_no"`
	GrantedAt        time.Time  `json:"granted_at"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	State            string     `json:"state"`
	Note             string     `json:"note,omitempty"`
	RevocationReason string     `json:"revocation_reason,omitempty"`
}

type LongTermAuthorizationFilter struct {
	Query  string
	State  string
	Limit  int
	Offset int
}

type LongTermAuthorizationPage struct {
	Authorizations []LongTermAuthorization `json:"authorizations"`
	Total          int                     `json:"total"`
}

type Summary struct {
	State         string     `json:"state"`
	TierCode      string     `json:"tier_code,omitempty"`
	TierName      string     `json:"tier_name,omitempty"`
	ActiveUntil   *time.Time `json:"active_until,omitempty"`
	NextStartsAt  *time.Time `json:"next_starts_at,omitempty"`
	LastExpiredAt *time.Time `json:"last_expired_at,omitempty"`
}

type CreateOffer struct {
	Name           string
	TierCode       string
	ValidityType   string
	DurationDays   *int
	FixedExpiresAt *time.Time
	ClaimStartAt   time.Time
	ClaimEndAt     time.Time
	TargetAccount  string
}

type DirectGrant struct {
	TargetAccount  string
	TierCode       string
	ValidityType   string
	DurationDays   *int
	FixedExpiresAt *time.Time
}

type BulkGrant struct {
	RequestID      string
	TierCode       string
	ValidityType   string
	DurationDays   *int
	FixedExpiresAt *time.Time
}

type BulkGrantResult struct {
	BatchID        string `json:"batch_id"`
	RecipientCount int    `json:"recipient_count"`
	SuccessCount   int    `json:"success_count"`
}

type RedemptionCode struct {
	ID                  string     `json:"id"`
	MaskedCode          string     `json:"masked_code"`
	Code                string     `json:"code,omitempty"`
	TierCode            string     `json:"tier_code,omitempty"`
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

type QuotaRedemptionCode struct {
	ID              string     `json:"id"`
	MaskedCode      string     `json:"masked_code"`
	Code            string     `json:"code,omitempty"`
	Amount          int        `json:"amount"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	RedeemedAccount string     `json:"redeemed_account,omitempty"`
	RedeemedAt      *time.Time `json:"redeemed_at,omitempty"`
	RevokedAt       *time.Time `json:"revoked_at,omitempty"`
}
type QuotaCodePage struct {
	Codes []QuotaRedemptionCode `json:"codes"`
	Total int                   `json:"total"`
}
type QuotaCodeFilter struct {
	Status        string
	TargetAccount string
	CodeHash      string
	Limit         int
	Offset        int
}
type QuotaRedemptionResult struct {
	Amount          int  `json:"amount"`
	Balance         int  `json:"balance"`
	AlreadyRedeemed bool `json:"already_redeemed"`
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
	Unlimited     bool
	Limit         int
	UsedBefore    int
	Selected      int
	UsedAfter     int
	FreeUsed      int
	PermanentUsed int
}
