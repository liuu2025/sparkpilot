package httpapi

import (
	"net/http"
	"net/http/httptest"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"testing"
)

func TestUnauthenticatedLoginIsRejected(t *testing.T) {
	mux := http.NewServeMux()
	Handler{Owner: func(*http.Request) (string, bool) { return "", false }}.Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/douyin/login-sessions", nil))
	if w.Code != 401 {
		t.Fatalf("got %d", w.Code)
	}
}
func TestMissingSessionDoesNotExposeAnything(t *testing.T) {
	mux := http.NewServeMux()
	Handler{Service: application.New(nil, nil, nil, application.Config{}), Owner: func(*http.Request) (string, bool) { return "user", true }}.Register(mux)
	for _, suffix := range []string{"", "/qr", "/qr-link"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/douyin/login-sessions/not-owned"+suffix, nil))
		if w.Code != 404 {
			t.Fatalf("got %d", w.Code)
		}
	}
}
