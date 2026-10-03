package host

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAllowedHostsAcceptsConfiguredPublicHost(t *testing.T) {
	handler := allowedHosts(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), "https://app.example.test")
	request := httptest.NewRequest(http.MethodGet, "http://app.example.test/health", nil)
	request.Host = "app.example.test"
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("configured public host was rejected: %d", response.Code)
	}
}

func TestAllowedHostsRejectsForeignHostAndOrigin(t *testing.T) {
	handler := allowedHosts(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), "https://app.example.test")
	for name, values := range map[string][2]string{
		"foreign host":   {"example.com", "https://example.com"},
		"foreign origin": {"app.example.test", "https://example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			host, origin := values[0], values[1]
			request := httptest.NewRequest(http.MethodGet, "http://"+host+"/health", nil)
			request.Host = host
			request.Header.Set("Origin", origin)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("request was not rejected: %d", response.Code)
			}
		})
	}
}
