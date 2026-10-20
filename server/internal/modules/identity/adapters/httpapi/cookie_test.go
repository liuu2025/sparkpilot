package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestSecureCookieBehindHTTPSReverseProxy(t *testing.T) {
	request := httptest.NewRequest("POST", "http://sparkpilot:6010/api/v1/auth/logout", nil)
	request.Header.Set("X-Forwarded-Proto", "https")
	response := httptest.NewRecorder()
	setSessionCookie(response, request, "token")
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || cookies[0].MaxAge != 3*24*60*60 {
		t.Fatalf("unexpected reverse-proxied HTTPS session cookie: %+v", cookies)
	}
}
