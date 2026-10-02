package webui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSPARoutesNeverMaskAPIErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>sparkpilot</html>"), 0600); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, dir)
	for _, item := range []struct {
		path   string
		status int
	}{{"/", 200}, {"/runs/123", 200}, {"/api/v1/missing", 404}, {"/assets/missing.js", 404}, {"/.env", 404}} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest("GET", item.path, nil))
		if recorder.Code != item.status {
			t.Fatalf("%s got %d", item.path, recorder.Code)
		}
		if item.status == 404 && strings.Contains(recorder.Body.String(), "sparkpilot") {
			t.Fatal("404 returned SPA")
		}
	}
}
