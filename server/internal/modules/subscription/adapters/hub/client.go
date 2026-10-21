package hub

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sparkpilot/server/internal/modules/subscription/domain"
	"strings"
	"time"
)

type Client struct {
	BaseURL, AppID, Key, QuotaEntitlement, QuotaUnit string
	HTTP                                             *http.Client
}
type Error struct {
	Status     int
	Code       string
	RetryAfter time.Duration
}

func (e *Error) Error() string             { return "card center: " + e.Code }
func (e *Error) MachineCode() string       { return e.Code }
func (e *Error) HTTPStatus() int           { return e.Status }
func (e *Error) RetryDelay() time.Duration { return e.RetryAfter }
func (c Client) request(path string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/api/card-center/v1/"+path, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid card center address")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-App-ID", c.AppID)
	req.Header.Set("X-App-Key", c.Key)
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return errors.New("card center connection failed")
	}
	defer resp.Body.Close()
	var env struct {
		Code  int             `json:"code"`
		Error string          `json:"error"`
		Data  json.RawMessage `json:"data"`
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 64*1024))
	if err = decoder.Decode(&env); err != nil {
		return errors.New("invalid card center response")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("invalid card center response")
	}
	if resp.StatusCode != 200 || env.Code != 0 {
		if env.Error == "" {
			return errors.New("unknown card center response")
		}
		retry := time.Minute
		if value, e := time.ParseDuration(resp.Header.Get("Retry-After") + "s"); e == nil && value > retry {
			retry = value
		}
		return &Error{Status: resp.StatusCode, Code: env.Error, RetryAfter: retry}
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return errors.New("missing card center data")
	}
	return json.Unmarshal(env.Data, out)
}
func (c Client) declaration() map[string]any {
	return map[string]any{"schema_version": 2, "capabilities": []any{
		map[string]any{"entitlement": "member", "type": "duration", "rule_version": 1},
		map[string]any{"entitlement": c.QuotaEntitlement, "type": "quota", "rule_version": 1, "unit": c.QuotaUnit},
	}, "capability_limits": []any{
		map[string]any{"entitlement": "member", "type": "duration", "rule_version": 1, "max_duration_days": 365},
		map[string]any{"entitlement": c.QuotaEntitlement, "type": "quota", "rule_version": 1, "unit": c.QuotaUnit, "supports_expiring_quota": false, "max_quota_amount": 1000000},
	}}
}
func (c Client) Preview(code string) (domain.HubPreview, error) {
	p := c.declaration()
	p["code"] = code
	var out domain.HubPreview
	err := c.request("preview", p, &out)
	return out, err
}
func (c Client) Redeem(r domain.HubRedemption) (domain.HubResult, error) {
	p := c.declaration()
	p["code"] = r.Code
	p["user_id"] = r.UserID
	p["request_id"] = r.RequestID
	var out domain.HubResult
	err := c.request("redeem", p, &out)
	return out, err
}
func (c Client) Result(r domain.HubRedemption) (domain.HubResult, error) {
	var out domain.HubResult
	err := c.request("result", map[string]any{"schema_version": 2, "user_id": r.UserID, "request_id": r.RequestID}, &out)
	return out, err
}
