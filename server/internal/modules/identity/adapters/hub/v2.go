package hub

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sparkpilot/server/internal/modules/identity/domain"
	"strings"
	"time"
)

type V2Error struct {
	Status int
	Kind   string
	Delay  time.Duration
}

func (e *V2Error) Error() string             { return "verification hub: " + e.Kind }
func (e *V2Error) MachineCode() string       { return e.Kind }
func (e *V2Error) RetryDelay() time.Duration { return e.Delay }

type v2Data struct {
	Code              string `json:"code"`
	PollToken         string `json:"poll_token"`
	Project           string `json:"project"`
	ProjectName       string `json:"project_name"`
	RequestID         string `json:"request_id"`
	SessionTag        string `json:"session_tag"`
	ProtocolVersion   int    `json:"protocol_version"`
	ExpireSeconds     int    `json:"expire_seconds"`
	ExpiresAt         int64  `json:"expires_at"`
	RecoveryExpiresAt int64  `json:"recovery_expires_at"`
	ResultExpiresAt   int64  `json:"result_expires_at"`
	VerifiedAt        int64  `json:"verified_at"`
	Verified          bool   `json:"verified"`
	Valid             bool   `json:"valid"`
	OpenID            string `json:"openid"`
	Status            string `json:"status"`
}

func (c Client) v2(path string, payload any) (v2Data, error) {
	var data v2Data
	raw, err := json.Marshal(payload)
	if err != nil {
		return data, err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/api/code/v2/"+path, bytes.NewReader(raw))
	if err != nil {
		return data, errors.New("invalid verification hub address")
	}
	req.Header.Set("Content-Type", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return data, errors.New("verification hub connection failed")
	}
	defer resp.Body.Close()
	var env struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 64*1024))
	if err = decoder.Decode(&env); err != nil {
		return data, errors.New("invalid verification hub response")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return data, errors.New("invalid verification hub response")
	}
	if resp.StatusCode != 200 || env.Code != 0 {
		var e struct {
			Kind string `json:"error_type"`
		}
		_ = json.Unmarshal(env.Data, &e)
		if e.Kind == "" {
			e.Kind = "unknown_error"
		}
		delay := 5 * time.Second
		if resp.StatusCode == 429 {
			delay = time.Minute
		}
		if d, parseErr := time.ParseDuration(resp.Header.Get("Retry-After") + "s"); parseErr == nil && d > delay {
			delay = d
		}
		return data, &V2Error{Status: resp.StatusCode, Kind: e.Kind, Delay: delay}
	}
	if err = json.Unmarshal(env.Data, &data); err != nil {
		return data, errors.New("invalid verification hub data")
	}
	if data.ProtocolVersion != 2 || data.Project != c.Project {
		return data, errors.New("verification hub protocol or project mismatch")
	}
	return data, nil
}
func (c Client) CreateV2(expire int, request, tag string) (domain.HubCode, error) {
	d, err := c.v2("create", map[string]any{"project": c.Project, "key": c.Key, "request_id": request, "session_tag": tag, "expire_seconds": expire})
	if err != nil {
		return domain.HubCode{}, err
	}
	if d.RequestID != request || len(d.Code) != 6 || len(d.PollToken) != 48 || d.ExpiresAt <= 0 || d.RecoveryExpiresAt < d.ExpiresAt {
		return domain.HubCode{}, errors.New("invalid verification create context")
	}
	for _, ch := range d.Code {
		if ch < '0' || ch > '9' {
			return domain.HubCode{}, errors.New("invalid verification code")
		}
	}
	for _, ch := range d.PollToken {
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f') {
			return domain.HubCode{}, errors.New("invalid poll token")
		}
	}
	return domain.HubCode{Code: d.Code, PollToken: d.PollToken, Project: d.Project, ProjectName: d.ProjectName, ExpireSeconds: d.ExpireSeconds, ExpiresAt: d.ExpiresAt, RecoveryExpiresAt: d.RecoveryExpiresAt}, nil
}
func (c Client) CheckV2(token, tag string) (domain.HubCheck, error) {
	d, err := c.v2("check", map[string]string{"poll_token": token})
	if err != nil {
		return domain.HubCheck{}, err
	}
	if d.SessionTag != tag || d.ExpiresAt <= 0 || ((d.Status != "pending" || d.Verified) && (d.Status != "verified" || !d.Verified)) {
		return domain.HubCheck{}, errors.New("invalid verification check context")
	}
	if d.Verified && (d.OpenID == "" || d.VerifiedAt <= 0 || d.ResultExpiresAt <= d.VerifiedAt) {
		return domain.HubCheck{}, errors.New("invalid verification result")
	}
	return domain.HubCheck{Verified: d.Verified, Subject: d.OpenID, Project: d.Project, Status: d.Status, ResultExpiresAt: d.ResultExpiresAt, VerifiedAt: d.VerifiedAt}, nil
}
func (c Client) VerifyUniversalV2(code, request, tag string) (domain.HubCheck, error) {
	d, err := c.v2("verify-universal", map[string]string{"project": c.Project, "key": c.Key, "code": code, "request_id": request, "session_tag": tag})
	if err != nil {
		return domain.HubCheck{}, err
	}
	if !d.Valid || d.RequestID != request || d.SessionTag != tag || d.OpenID == "" || d.VerifiedAt <= 0 || d.ResultExpiresAt <= d.VerifiedAt {
		return domain.HubCheck{}, errors.New("invalid verification universal context")
	}
	return domain.HubCheck{Verified: true, Subject: d.OpenID, Project: d.Project, Status: "verified", ResultExpiresAt: d.ResultExpiresAt, VerifiedAt: d.VerifiedAt}, nil
}
