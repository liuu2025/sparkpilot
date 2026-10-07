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

func (c Client) Create(expireSeconds int, sessionTag string) (domain.HubCode, error) {
	if !c.configured() {
		return domain.HubCode{}, errors.New("verification hub is not configured")
	}
	payload, _ := json.Marshal(map[string]any{"project": c.Project, "key": c.Key, "expire_seconds": expireSeconds, "session_tag": sessionTag})
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/api/code/create", bytes.NewReader(payload))
	if err != nil {
		return domain.HubCode{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	var data struct {
		Code          string `json:"code"`
		PollToken     string `json:"poll_token"`
		Project       string `json:"project"`
		ProjectName   string `json:"project_name"`
		ExpireSeconds int    `json:"expire_seconds"`
	}
	if err = c.do(req, &data); err != nil {
		return domain.HubCode{}, err
	}
	if err = c.validateProject(data.Project); err != nil {
		return domain.HubCode{}, err
	}
	if strings.TrimSpace(data.PollToken) == "" {
		return domain.HubCode{}, errors.New("verification hub did not return a poll token")
	}
	return domain.HubCode{Code: data.Code, PollToken: data.PollToken, Project: data.Project,
		ProjectName: data.ProjectName, ExpireSeconds: data.ExpireSeconds}, nil
}

func (c Client) Check(pollToken string) (domain.HubCheck, error) {
	if !c.configured() {
		return domain.HubCheck{}, errors.New("verification hub is not configured")
	}
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/api/code/check?poll_token=" + url.QueryEscape(pollToken)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return domain.HubCheck{}, err
	}
	response, result, err := c.request(req)
	if err != nil {
		return domain.HubCheck{}, err
	}
	if response.StatusCode == http.StatusNotFound || result.Code == http.StatusNotFound {
		return domain.HubCheck{Status: "expired", ErrorType: "code_not_found"}, nil
	}
	if response.StatusCode != http.StatusOK || result.Code != 0 {
		return domain.HubCheck{}, rejectedError(response.StatusCode, result)
	}
	var data struct {
		Verified    bool   `json:"verified"`
		OpenID      string `json:"openid"`
		Project     string `json:"project"`
		ProjectName string `json:"project_name"`
		Status      string `json:"status"`
		ErrorType   string `json:"error_type"`
	}
	if err = json.Unmarshal(result.Data, &data); err != nil {
		return domain.HubCheck{}, errors.New("verification hub returned invalid data")
	}
	if data.Status == "expired" || data.ErrorType == "code_not_found" {
		return domain.HubCheck{Status: "expired", ErrorType: data.ErrorType}, nil
	}
	if data.Verified {
		if err = c.validateProject(data.Project); err != nil {
			return domain.HubCheck{}, err
		}
	}
	return domain.HubCheck{Verified: data.Verified, Subject: data.OpenID, Project: data.Project,
		ProjectName: data.ProjectName, Status: data.Status, ErrorType: data.ErrorType}, nil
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
	response, result, err := c.request(req)
	if err != nil {
		return domain.HubCheck{}, err
	}
	// Expired, consumed and nonexistent codes are authentication rejections,
	// not communication failures.
	if response.StatusCode == http.StatusNotFound || result.Code == http.StatusNotFound || result.Code == 40002 {
		return domain.HubCheck{Verified: false}, nil
	}
	if response.StatusCode != http.StatusOK || result.Code != 0 {
		return domain.HubCheck{}, rejectedError(response.StatusCode, result)
	}
	var data struct {
		Valid       bool   `json:"valid"`
		OpenID      string `json:"openid"`
		Project     string `json:"project"`
		ProjectName string `json:"project_name"`
		ErrorType   string `json:"error_type"`
	}
	if err = json.Unmarshal(result.Data, &data); err != nil {
		return domain.HubCheck{}, errors.New("verification hub returned invalid data")
	}
	if data.Valid {
		if err = c.validateProject(data.Project); err != nil {
			return domain.HubCheck{}, err
		}
	}
	return domain.HubCheck{Verified: data.Valid, Subject: data.OpenID, Project: data.Project,
		ProjectName: data.ProjectName, ErrorType: data.ErrorType}, nil
}

func (c Client) do(req *http.Request, target any) error {
	response, result, err := c.request(req)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK || result.Code != 0 {
		return rejectedError(response.StatusCode, result)
	}
	if err = json.Unmarshal(result.Data, target); err != nil {
		return errors.New("verification hub returned invalid data")
	}
	return nil
}

func (c Client) request(req *http.Request) (*http.Response, envelope, error) {
	response, err := c.httpClient().Do(req)
	if err != nil {
		return nil, envelope{}, err
	}
	defer response.Body.Close()
	var result envelope
	decoder := json.NewDecoder(io.LimitReader(response.Body, 64*1024))
	if err = decoder.Decode(&result); err != nil {
		return nil, envelope{}, errors.New("verification hub returned an invalid response")
	}
	return response, result, nil
}

func (c Client) validateProject(project string) error {
	if strings.TrimSpace(project) != strings.TrimSpace(c.Project) {
		return fmt.Errorf("verification hub returned unexpected project %q", project)
	}
	return nil
}

func rejectedError(status int, result envelope) error {
	message := strings.TrimSpace(result.Message)
	if len(message) > 160 {
		message = message[:160]
	}
	return fmt.Errorf("verification hub rejected request (http %d, code %d, message %q)", status, result.Code, message)
}
