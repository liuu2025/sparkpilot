package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientUsesPollTokenProtocolAndKeepsCredentialsServerSide(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/code/create":
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input["project"] != "sparkpilot" || input["key"] != "secret" || input["session_tag"] != "session-a" {
				t.Fatalf("unexpected create request: %+v err=%v", input, err)
			}
			if _, exists := input["extra"]; exists {
				t.Fatalf("legacy extra field must not be sent: %+v", input)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"code":"123456","poll_token":"poll-a","project":"sparkpilot","project_name":"Sparkpilot 抖音助手","expire_seconds":180}}`))
		case "/api/code/check":
			if r.URL.Query().Get("poll_token") != "poll-a" || r.URL.Query().Has("code") || r.URL.Query().Has("key") || r.Header.Get("Authorization") != "" {
				t.Fatalf("unexpected check request: %s headers=%v", r.URL.RawQuery, r.Header)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"verified":true,"openid":"subject","project":"sparkpilot","project_name":"Sparkpilot 抖音助手"}}`))
		case "/api/code/verify-universal":
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input["project"] != "sparkpilot" || input["key"] != "secret" {
				t.Fatalf("unexpected universal request: %+v err=%v", input, err)
			}
			switch input["code"] {
			case "000000":
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":404,"data":{"valid":false,"error_type":"code_not_found"}}`))
			case "111111":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":40002,"data":{"valid":false,"error_type":"code_already_used"}}`))
			case "654321":
				_, _ = w.Write([]byte(`{"code":0,"data":{"valid":true,"openid":"subject","project":"sparkpilot","project_name":"Sparkpilot 抖音助手"}}`))
			default:
				t.Fatalf("unexpected universal code: %+v", input)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, Project: "sparkpilot", Key: "secret", HTTP: server.Client()}
	created, err := client.Create(180, "session-a")
	if err != nil || created.Code != "123456" || created.PollToken != "poll-a" || created.Project != "sparkpilot" || created.ExpireSeconds != 180 {
		t.Fatalf("create=%+v err=%v", created, err)
	}
	checked, err := client.Check(created.PollToken)
	if err != nil || !checked.Verified || checked.Subject != "subject" || checked.Project != "sparkpilot" {
		t.Fatalf("check=%+v err=%v", checked, err)
	}
	universal, err := client.VerifyUniversal("654321")
	if err != nil || !universal.Verified || universal.Subject != "subject" || universal.Project != "sparkpilot" {
		t.Fatalf("universal=%+v err=%v", universal, err)
	}
	for _, code := range []string{"000000", "111111"} {
		invalid, invalidErr := client.VerifyUniversal(code)
		if invalidErr != nil || invalid.Verified {
			t.Fatalf("code=%s result=%+v err=%v", code, invalid, invalidErr)
		}
	}
}

func TestClientMapsExpiredCheckAndRejectsWrongProject(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("poll_token") {
		case "expired":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":404,"data":{"verified":false,"status":"expired","error_type":"code_not_found"}}`))
		default:
			_, _ = w.Write([]byte(`{"code":0,"data":{"verified":true,"openid":"subject","project":"another_project"}}`))
		}
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, Project: "sparkpilot", Key: "secret", HTTP: server.Client()}
	expired, err := client.Check("expired")
	if err != nil || expired.Status != "expired" || expired.Verified {
		t.Fatalf("expired=%+v err=%v", expired, err)
	}
	if _, err = client.Check("wrong-project"); err == nil {
		t.Fatal("verified response from another project was accepted")
	}
}
