package hub

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sparkpilot/server/internal/modules/identity/domain"
	"strings"
	"time"
)

type Client struct {
	BaseURL string
	Project string
	Key     string
	HTTP    *http.Client
}

type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (c Client) configured() bool {
	return strings.TrimSpace(c.BaseURL) != "" && strings.TrimSpace(c.Project) != "" && strings.TrimSpace(c.Key) != ""
}

func (c Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 8 * time.Second}
}

func (c Client) Create(expireSeconds int, extra string) (domain.HubCode, error) {
	if !c.configured() {
		return domain.HubCode{}, errors.New("verification hub is not configured")
	}
	payload, _ := json.Marshal(map[string]any{"project": c.Project, "key": c.Key, "expire_seconds": expireSeconds, "extra": extra})
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/api/code/create", bytes.NewReader(payload))
	if err != nil {
		return domain.HubCode{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	var data struct {
		Code          string `json:"code"`
		ExpireSeconds int    `json:"expire_seconds"`
	}
	if err = c.do(req, &data); err != nil {
		return domain.HubCode{}, err
	}
	return domain.HubCode{Code: data.Code, ExpireSeconds: data.ExpireSeconds}, nil
}

func (c Client) Check(code string) (domain.HubCheck, error) {
	if !c.configured() {
		return domain.HubCheck{}, errors.New("verification hub is not configured")
	}
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/api/code/check?code=" + url.QueryEscape(code)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return domain.HubCheck{}, err
	}
	var data struct {
		Verified bool   `json:"verified"`
		OpenID   string `json:"openid"`
		Extra    string `json:"extra"`
	}
	if err = c.do(req, &data); err != nil {
		return domain.HubCheck{}, err
	}
	return domain.HubCheck{Verified: data.Verified, Subject: data.OpenID, Extra: data.Extra}, nil
}

func (c Client) VerifyUniversal(code string) (domain.HubCheck, error) {
	if !c.configured() {
		return domain.HubCheck{}, errors.New("verification hub is not configured")
	}
	payload, _ := json.Marshal(map[string]string{"project": c.Project, "key": c.Key, "code": code})
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/api/code/verify-universal", bytes.NewReader(payload))
	if err != nil {
		return domain.HubCheck{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := c.httpClient().Do(req)
	if err != nil {
		return domain.HubCheck{}, err
	}
	defer response.Body.Close()
	var result envelope
	decoder := json.NewDecoder(io.LimitReader(response.Body, 64*1024))
	if err = decoder.Decode(&result); err != nil {
		return domain.HubCheck{}, errors.New("verification hub returned an invalid response")
	}
	// The hub uses 404/code=404 for an expired, consumed or nonexistent
	// universal code. That is a normal authentication rejection rather than a
	// communication failure.
	if response.StatusCode == http.StatusNotFound || result.Code == http.StatusNotFound {
		return domain.HubCheck{Verified: false}, nil
	}
	if response.StatusCode != http.StatusOK || result.Code != 0 {
		message := strings.TrimSpace(result.Message)
		if len(message) > 160 {
			message = message[:160]
		}
		return domain.HubCheck{}, fmt.Errorf("verification hub rejected request (http %d, code %d, message %q)", response.StatusCode, result.Code, message)
	}
	var data struct {
		Valid   bool   `json:"valid"`
		OpenID  string `json:"openid"`
		Project string `json:"project"`
	}
	if err = json.Unmarshal(result.Data, &data); err != nil {
		return domain.HubCheck{}, errors.New("verification hub returned invalid data")
	}
	// The request has already been scoped and authenticated with the configured
	// project ID and key. Some hub deployments return the project's Chinese
	// display name here instead of its English ID, so this response field must
	// not be used for a second equality check.
	return domain.HubCheck{Verified: data.Valid, Subject: data.OpenID, Project: data.Project}, nil
}

func (c Client) do(req *http.Request, target any) error {
	response, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	var result envelope
	decoder := json.NewDecoder(io.LimitReader(response.Body, 64*1024))
	if err = decoder.Decode(&result); err != nil {
		return errors.New("verification hub returned an invalid response")
	}
	if response.StatusCode != http.StatusOK || result.Code != 0 {
		return fmt.Errorf("verification hub rejected request (http %d, code %d)", response.StatusCode, result.Code)
	}
	if err = json.Unmarshal(result.Data, target); err != nil {
		return errors.New("verification hub returned invalid data")
	}
	return nil
}
