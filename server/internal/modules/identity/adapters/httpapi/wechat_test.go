package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sparkpilot/server/internal/modules/identity/application"
	"sparkpilot/server/internal/modules/identity/domain"
	"testing"
	"time"
)

type verificationTestRepository struct{}

func (verificationTestRepository) Load() ([]domain.Credential, error) { return nil, nil }
func (verificationTestRepository) RegisterVerified(_ domain.VerifiedRegistration, id string, _ time.Time) (domain.User, bool, error) {
	return domain.User{ID: id, Role: "admin", Status: "active", LifecycleNo: 1}, true, nil
}

type verificationTestHub struct {
	pollToken string
	creates   int
}

func (h *verificationTestHub) Create(_ int, sessionTag string) (domain.HubCode, error) {
	if sessionTag == "" {
		return domain.HubCode{}, application.ErrVerificationUnavailable
	}
	h.pollToken = "poll-token"
	h.creates++
	return domain.HubCode{Code: "123456", PollToken: h.pollToken, Project: "sparkpilot", ExpireSeconds: 180}, nil
}
func (h *verificationTestHub) Check(pollToken string) (domain.HubCheck, error) {
	if pollToken != h.pollToken {
		return domain.HubCheck{}, application.ErrAttemptIntegrity
	}
	return domain.HubCheck{Verified: true, Subject: "openid", Project: "sparkpilot"}, nil
}
func (h *verificationTestHub) VerifyUniversal(string) (domain.HubCheck, error) {
	return domain.HubCheck{}, nil
}

func TestWechatAttemptCookieBindsAndReusesBrowserFlow(t *testing.T) {
	identity, err := application.New(verificationTestRepository{})
	if err != nil {
		t.Fatal(err)
	}
	hub := &verificationTestHub{}
	handler := Handler{Service: identity, Wechat: application.NewWechatService(hub, identity)}
	mux := http.NewServeMux()
	handler.Register(mux)

	start := func(cookie *http.Cookie) (domain.VerificationAttempt, *http.Cookie) {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/wechat/attempts", bytes.NewBufferString(`{"purpose":"login"}`))
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusCreated {
			t.Fatalf("start status=%d body=%s", response.Code, response.Body.String())
		}
		var attempt domain.VerificationAttempt
		if err := json.NewDecoder(response.Body).Decode(&attempt); err != nil {
			t.Fatal(err)
		}
		for _, candidate := range response.Result().Cookies() {
			if candidate.Name == verificationFlowCookie {
				return attempt, candidate
			}
		}
		t.Fatal("verification flow cookie missing")
		return domain.VerificationAttempt{}, nil
	}

	first, flowCookie := start(nil)
	second, _ := start(flowCookie)
	if second.ID != first.ID || second.Code != first.Code || hub.creates != 1 {
		t.Fatalf("attempt was not reused: first=%+v second=%+v creates=%d", first, second, hub.creates)
	}

	withoutCookie := httptest.NewRecorder()
	mux.ServeHTTP(withoutCookie, httptest.NewRequest(http.MethodGet, "/api/v1/auth/wechat/attempts/"+first.ID, nil))
	if withoutCookie.Code != http.StatusForbidden {
		t.Fatalf("unbound browser status=%d body=%s", withoutCookie.Code, withoutCookie.Body.String())
	}

	checkRequest := httptest.NewRequest(http.MethodGet, "/api/v1/auth/wechat/attempts/"+first.ID, nil)
	checkRequest.AddCookie(flowCookie)
	checkResponse := httptest.NewRecorder()
	mux.ServeHTTP(checkResponse, checkRequest)
	if checkResponse.Code != http.StatusOK {
		t.Fatalf("bound browser status=%d body=%s", checkResponse.Code, checkResponse.Body.String())
	}
	foundSession := false
	for _, cookie := range checkResponse.Result().Cookies() {
		foundSession = foundSession || cookie.Name == "sparkpilot_session" && cookie.Value != ""
	}
	if !foundSession {
		t.Fatal("verified browser did not receive a platform session")
	}
}

func TestVerificationContextIsEstablishedBeforeAnyHubMutation(t *testing.T) {
	h := Handler{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /context", h.wechatContext)
	first := httptest.NewRecorder()
	mux.ServeHTTP(first, httptest.NewRequest("GET", "/context", nil))
	if first.Code != 204 || len(first.Result().Cookies()) != 1 {
		t.Fatalf("context status=%d", first.Code)
	}
	cookie := first.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.Value == "" || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("invalid binding cookie")
	}
	req := httptest.NewRequest("GET", "/context", nil)
	req.AddCookie(cookie)
	again := httptest.NewRecorder()
	mux.ServeHTTP(again, req)
	if again.Result().Cookies()[0].Value != cookie.Value {
		t.Fatal("context unexpectedly changed")
	}
}
