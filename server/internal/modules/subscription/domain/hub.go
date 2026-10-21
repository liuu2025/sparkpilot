package domain

import "encoding/json"

type HubRule struct {
	Entitlement string `json:"entitlement"`
	Type        string `json:"type"`
	RuleVersion int    `json:"rule_version"`
	Unit        string `json:"unit,omitempty"`
	Days        int64  `json:"days,omitempty"`
	Amount      int64  `json:"amount,omitempty"`
	ValidDays   int64  `json:"valid_days,omitempty"`
}
type HubSnapshot struct {
	SchemaVersion int     `json:"schema_version"`
	PlanID        string  `json:"plan_id"`
	PlanVersion   int     `json:"plan_version"`
	Name          string  `json:"name"`
	Rule          HubRule `json:"rule"`
}
type HubPreview struct {
	SchemaVersion  int         `json:"schema_version"`
	CardID         string      `json:"card_id"`
	Status         string      `json:"status"`
	RedeemUntil    int64       `json:"redeem_until"`
	Snapshot       HubSnapshot `json:"snapshot"`
	Supported      bool        `json:"supported"`
	ParameterCheck struct {
		Version   int      `json:"version"`
		Supported bool     `json:"supported"`
		Reasons   []string `json:"reasons"`
	} `json:"parameter_check"`
}
type HubResult struct {
	SchemaVersion  int         `json:"schema_version"`
	ID             string      `json:"id"`
	AppID          string      `json:"app_id"`
	CardID         string      `json:"card_id"`
	RequestID      string      `json:"request_id"`
	UserID         string      `json:"user_id"`
	Snapshot       HubSnapshot `json:"snapshot"`
	RedeemedAt     int64       `json:"redeemed_at"`
	QuotaExpiresAt int64       `json:"quota_expires_at"`
}
type HubRedemption struct {
	Name            string          `json:"name,omitempty"`
	Days            int64           `json:"days,omitempty"`
	Amount          int64           `json:"amount,omitempty"`
	PlatformAccount string          `json:"platform_account,omitempty"`
	Seq             int64           `json:"-"`
	RequestID       string          `json:"id"`
	AppID           string          `json:"-"`
	OwnerID         string          `json:"-"`
	Lifecycle       int             `json:"-"`
	UserID          string          `json:"-"`
	Code            string          `json:"-"`
	State           string          `json:"state"`
	CardID          string          `json:"-"`
	Preview         json.RawMessage `json:"-"`
	Result          json.RawMessage `json:"-"`
	ErrorCode       string          `json:"error_code,omitempty"`
	EntitlementID   *int64          `json:"entitlement_id,omitempty"`
	LedgerID        *int64          `json:"ledger_id,omitempty"`
}
