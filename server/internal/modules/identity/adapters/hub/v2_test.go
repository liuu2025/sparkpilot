package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestV2UsesServerOnlyContextAndRejectsUnboundResults(t *testing.T) {
	request, tag := "request-0123456789", "session-0123456789"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RawQuery != "" {
			t.Errorf("unsafe request method or URL")
		}
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		now := time.Now().Unix()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/code/v2/create":
			if in["project"] != "sparkpilot" || in["key"] != "private-key" || in["request_id"] != request || in["session_tag"] != tag {
				t.Errorf("missing context")
			}
			fmt.Fprintf(w, `{"code":0,"data":{"protocol_version":2,"project":"sparkpilot","request_id":%q,"code":"012345","poll_token":%q,"expire_seconds":180,"expires_at":%d,"recovery_expires_at":%d}}`, request, strings.Repeat("a", 48), now+180, now+900)
		case "/api/code/v2/check":
			if len(in) != 1 || in["poll_token"] != strings.Repeat("a", 48) {
				t.Errorf("unexpected check credentials")
			}
			fmt.Fprintf(w, `{"code":0,"data":{"protocol_version":2,"project":"sparkpilot","status":"verified","verified":true,"openid":"subject","session_tag":%q,"expires_at":%d,"verified_at":%d,"result_expires_at":%d}}`, tag, now+180, now, now+180)
		case "/api/code/v2/verify-universal":
			if in["request_id"] != request || in["session_tag"] != tag {
				t.Errorf("missing universal context")
			}
			fmt.Fprintf(w, `{"code":0,"data":{"protocol_version":2,"project":"sparkpilot","valid":true,"openid":"subject","request_id":%q,"session_tag":%q,"verified_at":%d,"result_expires_at":%d}}`, request, tag, now, now+300)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := Client{BaseURL: server.URL, Project: "sparkpilot", Key: "private-key", HTTP: server.Client()}
	created, err := c.CreateV2(180, request, tag)
	if err != nil || created.Code != "012345" {
		t.Fatalf("create=%+v err=%v", created, err)
	}
	checked, err := c.CheckV2(created.PollToken, tag)
	if err != nil || !checked.Verified {
		t.Fatalf("check=%+v err=%v", checked, err)
	}
	if _, err = c.CheckV2(created.PollToken, "other-session"); err == nil {
		t.Fatal("wrong session tag accepted")
	}
	if _, err = c.VerifyUniversalV2("012345", request, tag); err != nil {
		t.Fatal(err)
	}
	c.Project = "another-project"
	if _, err = c.CheckV2(created.PollToken, tag); err == nil {
		t.Fatal("wrong project accepted")
	}
}
func TestV2DoesNotFallBackAndHonorsRetryAfter(t *testing.T) {
	for _, status := range []int{404, 429} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Retry-After", "90")
				w.WriteHeader(status)
				fmt.Fprintf(w, `{"code":%d,"data":{"error_type":"rate_limited"}}`, status)
			}))
			defer server.Close()
			c := Client{BaseURL: server.URL, Project: "app", Key: "private-key"}
			_, err := c.CreateV2(180, "request-0123456789", "session-0123456789")
			if err == nil || calls != 1 {
				t.Fatalf("fallback or no error: calls=%d err=%v", calls, err)
			}
			if strings.Contains(err.Error(), "private-key") {
				t.Fatal("key in error")
			}
			if status == 429 && err.(*V2Error).RetryDelay() != 90*time.Second {
				t.Fatal("Retry-After ignored")
			}
		})
	}
}
