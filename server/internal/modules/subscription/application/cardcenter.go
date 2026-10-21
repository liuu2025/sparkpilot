package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"sparkpilot/server/internal/modules/subscription/domain"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrHubPending = errors.New("有中枢卡密正在处理或待恢复，请先完成原兑换")
var ErrHubUnavailable = errors.New("中枢卡密尚未配置，请联系管理员")

type CardHub interface {
	Preview(string) (domain.HubPreview, error)
	Redeem(domain.HubRedemption) (domain.HubResult, error)
	Result(domain.HubRedemption) (domain.HubResult, error)
}
type CardStore interface {
	AdminHub(admin, app string) ([]domain.HubRedemption, error)
	PrepareHub(owner, app, code string, now time.Time) (domain.HubRedemption, error)
	GetHub(owner, app, id string) (domain.HubRedemption, error)
	ListHub(owner, app string) ([]domain.HubRedemption, error)
	DueHub(app string, now time.Time) ([]domain.HubRedemption, error)
	LeaseHub(id, lease string, now time.Time) (bool, error)
	SaveHub(r domain.HubRedemption, lease string, retry time.Time) error
	CreditHub(r domain.HubRedemption, lease string, now time.Time) error
}
type CardCenter struct {
	Hub                                CardHub
	Store                              CardStore
	AppID, QuotaEntitlement, QuotaUnit string
}

func NormalizeHubCode(code string) (string, error) {
	if !utf8.ValidString(code) || len(code) < 1 || len(code) > 100 {
		return "", ErrCodeRequired
	}
	code = strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToUpper(r)
	}, code)
	if code == "" || len(code) > 100 || strings.IndexFunc(code, unicode.IsControl) >= 0 {
		return "", ErrCodeRequired
	}
	return code, nil
}
func (c *CardCenter) validSnapshot(s domain.HubSnapshot) bool {
	if s.SchemaVersion != 1 || s.PlanID == "" || s.PlanVersion < 1 || s.Name == "" || len(s.Name) > 120 || s.Rule.RuleVersion != 1 {
		return false
	}
	r := s.Rule
	if r.Entitlement == "member" && r.Type == "duration" {
		return r.Days >= 1 && r.Days <= 365 && r.Unit == "" && r.Amount == 0 && r.ValidDays == 0
	}
	return r.Entitlement == c.QuotaEntitlement && r.Type == "quota" && r.Unit == c.QuotaUnit && r.Amount >= 1 && r.Amount <= 1000000 && r.Days == 0 && r.ValidDays == 0
}
func (c *CardCenter) Start(owner, code string) (domain.HubRedemption, error) {
	code, err := NormalizeHubCode(code)
	if err != nil {
		return domain.HubRedemption{}, err
	}
	r, err := c.Store.PrepareHub(owner, c.AppID, code, time.Now())
	if err != nil {
		return r, err
	}
	c.Process(r)
	return c.Store.GetHub(owner, c.AppID, r.RequestID)
}
func (c *CardCenter) List(owner string) ([]domain.HubRedemption, error) {
	return c.Store.ListHub(owner, c.AppID)
}

// Process owns a short lease, never a SQLite transaction, during network IO.
// Once submitting is persisted, only the original request can resolve it.
func (c *CardCenter) Process(r domain.HubRedemption) {
	lease, err := randomRequestID()
	if err != nil {
		return
	}
	ok, err := c.Store.LeaseHub(r.RequestID, lease, time.Now())
	if err != nil || !ok {
		return
	}
	r, err = c.Store.GetHub(r.OwnerID, c.AppID, r.RequestID)
	if err != nil {
		return
	}
	retryDelay := time.Minute
	save := func() { _ = c.Store.SaveHub(r, lease, time.Now().Add(retryDelay)) }
	onError := func(e error) {
		r.ErrorCode = hubErrorCode(e)
		if r.ErrorCode == "idempotency_conflict" || r.ErrorCode == "application_replaced" {
			r.State = "review"
		}
		var retry interface{ RetryDelay() time.Duration }
		if errors.As(e, &retry) && retry.RetryDelay() > retryDelay {
			retryDelay = retry.RetryDelay()
		}
	}
	firstSubmission := false
	if r.State == "confirmed" {
		if err = c.Store.CreditHub(r, lease, time.Now()); err != nil {
			r.ErrorCode = "local_credit_pending"
			save()
		}
		return
	}
	if r.State == "prepared" {
		p, e := c.Hub.Preview(r.Code)
		if e != nil {
			onError(e)
			if definitivePreview(e) {
				r.State = "rejected"
			}
			save()
			return
		}
		if p.SchemaVersion != 1 || p.CardID == "" || p.ParameterCheck.Version != 2 || p.ParameterCheck.Reasons == nil {
			r.ErrorCode = "invalid_preview"
			r.State = "rejected"
			save()
			return
		}
		if p.Status != "unused" || !p.Supported || !p.ParameterCheck.Supported || len(p.ParameterCheck.Reasons) > 0 || !c.validSnapshot(p.Snapshot) {
			r.ErrorCode = "unsupported_or_unavailable_card"
			r.State = "rejected"
			save()
			return
		}
		r.CardID = p.CardID
		r.Preview, _ = json.Marshal(p)
		r.State = "submitting"
		r.ErrorCode = ""
		firstSubmission = true
		// Keep the lease while durably crossing the remote-mutation boundary.
		if err = c.Store.SaveHub(r, lease, time.Now().Add(time.Minute)); err != nil {
			return
		}
		ok, err = c.Store.LeaseHub(r.RequestID, lease, time.Now())
		if err != nil || !ok {
			return
		}
	}
	var out domain.HubResult
	var e error
	if firstSubmission {
		out, e = c.Hub.Redeem(r)
	} else {
		out, e = c.Hub.Result(r)
	}
	if e != nil {
		if firstSubmission {
			onError(e)
			switch r.ErrorCode {
			case "unsupported_rule", "unsupported_parameters", "card_not_found", "card_void", "card_expired", "already_redeemed", "invalid_code", "invalid_identity":
				r.State = "rejected"
			case "idempotency_conflict":
				r.State = "review"
			}
			save()
			return
		}
		if hubErrorCode(e) != "result_not_found" {
			onError(e)
			save()
			return
		}
		out, e = c.Hub.Redeem(r)
		if e != nil {
			onError(e)
			save()
			return
		}
	}
	var p domain.HubPreview
	if json.Unmarshal(r.Preview, &p) != nil || out.SchemaVersion != 1 || out.ID == "" || out.AppID != r.AppID || out.UserID != r.UserID || out.RequestID != r.RequestID || out.CardID != r.CardID || out.RedeemedAt <= 0 || out.RedeemedAt > time.Now().Unix()+60 || out.QuotaExpiresAt != 0 || !c.validSnapshot(out.Snapshot) || !reflect.DeepEqual(p.Snapshot, out.Snapshot) {
		r.State = "review"
		r.ErrorCode = "result_mismatch"
		r.Result, _ = json.Marshal(out)
		save()
		return
	}
	r.Result, _ = json.Marshal(out)
	r.State = "confirmed"
	r.ErrorCode = ""
	if err = c.Store.SaveHub(r, lease, time.Now().Add(time.Minute)); err != nil {
		return
	}
	ok, err = c.Store.LeaseHub(r.RequestID, lease, time.Now())
	if err != nil || !ok {
		return
	}
	if err = c.Store.CreditHub(r, lease, time.Now()); err != nil {
		r.ErrorCode = "local_credit_pending"
		save()
	}
}
func randomRequestID() (string, error) {
	raw := make([]byte, 16)
	_, err := rand.Read(raw)
	return hex.EncodeToString(raw), err
}
func hubErrorCode(err error) string {
	var e interface{ MachineCode() string }
	if errors.As(err, &e) {
		return e.MachineCode()
	}
	return "hub_unavailable"
}
func definitivePreview(err error) bool {
	var e interface{ HTTPStatus() int }
	return errors.As(err, &e) && (e.HTTPStatus() == 400 || e.HTTPStatus() == 404 || e.HTTPStatus() == 409)
}
func (c *CardCenter) Run(ctx context.Context) {
	run := func() {
		rows, err := c.Store.DueHub(c.AppID, time.Now())
		if err != nil {
			return
		}
		for _, r := range rows {
			if ctx.Err() != nil {
				return
			}
			c.Process(r)
		}
	}
	run()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
