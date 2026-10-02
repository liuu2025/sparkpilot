package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientKeepsKeyOnServerSideAndUsesExpectedProtocol(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/code/create":
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input["project"] != "sparkpilot" || input["key"] != "secret" || input["extra"] != "nonce" {
				t.Fatalf("unexpected create request: %+v err=%v", input, err)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"code":"123456","expire_seconds":300}}`))
		case "/api/code/check":
			if r.URL.Query().Get("code") != "123456" || r.URL.Query().Has("key") || r.Header.Get("Authorization") != "" {
				t.Fatalf("unexpected check request: %s headers=%v", r.URL.RawQuery, r.Header)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"verified":true,"openid":"subject","extra":"nonce"}}`))
		case "/api/code/verify-universal":
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input["project"] != "sparkpilot" || input["key"] != "secret" {
				t.Fatalf("unexpected universal request: %+v err=%v", input, err)
			}
			if input["code"] == "000000" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":404,"message":"code not found or expired"}`))
				return
			}
			if input["code"] != "654321" {
				t.Fatalf("unexpected universal code: %+v", input)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"valid":true,"openid":"subject","project":"Sparkpilot 抖音助手"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := Client{BaseURL: server.URL, Project: "sparkpilot", Key: "secret", HTTP: server.Client()}
	created, err := client.Create(300, "nonce")
	if err != nil || created.Code != "123456" || created.ExpireSeconds != 300 {
		t.Fatalf("create=%+v err=%v", created, err)
	}
	checked, err := client.Check(created.Code)
	if err != nil || !checked.Verified || checked.Subject != "subject" || checked.Extra != "nonce" {
		t.Fatalf("check=%+v err=%v", checked, err)
	}
	universal, err := client.VerifyUniversal("654321")
	if err != nil || !universal.Verified || universal.Subject != "subject" || universal.Project != "Sparkpilot 抖音助手" {
		t.Fatalf("universal=%+v err=%v", universal, err)
	}
	missing, err := client.VerifyUniversal("000000")
	if err != nil || missing.Verified {
		t.Fatalf("missing=%+v err=%v", missing, err)
	}
}
