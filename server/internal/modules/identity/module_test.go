package identity

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sparkpilot/server/internal/platform/database"
	"strings"
	"testing"
)

func TestPartialHubConfigurationFailsBeforeIdentityInitialization(t *testing.T) {
	values := []string{"https://hub.example.test", "synthetic-project", "synthetic-communication-key"}
	names := []string{"SPARKPILOT_VERIFICATION_HUB_URL", "SPARKPILOT_VERIFICATION_HUB_PROJECT", "SPARKPILOT_VERIFICATION_HUB_KEY"}
	for mask := 1; mask < 7; mask++ {
		config := HubConfig{}
		fields := []*string{&config.BaseURL, &config.Project, &config.Key}
		for i := range fields {
			if mask&(1<<i) != 0 {
				*fields[i] = values[i]
			} else {
				*fields[i] = " \t"
			}
		}
		// A nil DB proves that invalid configuration returns before data access.
		_, err := Register(http.NewServeMux(), nil, t.TempDir(), "http://localhost", config)
		if err == nil {
			t.Fatalf("partial configuration mask %d was accepted", mask)
		}
		for i, value := range values {
			if strings.Contains(err.Error(), value) {
				t.Fatal("error disclosed a configuration value")
			}
			if strings.Contains(err.Error(), names[i]) != (mask&(1<<i) == 0) {
				t.Fatal("error did not list exactly the missing field names")
			}
		}
	}
}

func TestBlankHubRemainsOptionalAndCompleteConfigurationDoesNotContactHubOnStartup(t *testing.T) {
	calls := 0
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer hub.Close()
	for _, tc := range []struct {
		name    string
		config  HubConfig
		enabled bool
	}{
		{"empty", HubConfig{}, false},
		{"whitespace", HubConfig{BaseURL: " ", Project: "\t", Key: "\n"}, false},
		{"complete", HubConfig{BaseURL: hub.URL, Project: "synthetic-project", Key: "synthetic-key"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataDir := t.TempDir()
			db, err := database.Open(filepath.Join(dataDir, "app.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			handler, err := Register(http.NewServeMux(), db, dataDir, "http://localhost", tc.config)
			if err != nil {
				t.Fatal(err)
			}
			if (handler.Wechat != nil) != tc.enabled {
				t.Fatal("unexpected verification availability")
			}
			_, keyErr := os.Stat(filepath.Join(dataDir, "identity", "hub-recovery.key"))
			if tc.enabled && keyErr != nil || !tc.enabled && !os.IsNotExist(keyErr) {
				t.Fatal("unexpected recovery key initialization")
			}
			var users int
			if err = db.QueryRow(`SELECT COUNT(*) FROM platform_users`).Scan(&users); err != nil || users != 0 {
				t.Fatal("startup should not create platform users")
			}
		})
	}
	if calls != 0 {
		t.Fatal("initialization contacted the external hub")
	}
}
