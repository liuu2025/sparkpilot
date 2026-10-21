package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func TestHubRecordPermissionsAndSecretRedaction(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('u','100001','user','',''),('a','100000','admin','','')`); err != nil {
		t.Fatal(err)
	}
	repo := subscriptionsqlite.Repository{DB: db, CodeKey: make([]byte, 32)}
	if _, err = repo.PrepareHub("u", "app", "PRIVATE-CARD", time.Now()); err != nil {
		t.Fatal(err)
	}
	service := application.New(repo)
	for _, enabled := range []bool{false, true} {
		if enabled {
			service.Center = &application.CardCenter{Store: repo, AppID: "app"}
		}
		owner := "u"
		mux := http.NewServeMux()
		NewHandler(service, func(*http.Request) (string, bool) { return owner, owner != "" }).Register(mux)
		call := func(path string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			return w
		}
		if got := call("/api/v1/admin/subscription/hub-redemptions"); got.Code != 403 {
			t.Fatalf("enabled=%t non-admin=%d %s", enabled, got.Code, got.Body.String())
		}
		got := call("/api/v1/subscription/hub-redemptions")
		if got.Code != 200 {
			t.Fatalf("user=%d", got.Code)
		}
		if enabled {
			var page struct {
				Records []map[string]any `json:"records"`
			}
			if err = json.Unmarshal(got.Body.Bytes(), &page); err != nil || len(page.Records) != 1 {
				t.Fatalf("page=%s err=%v", got.Body.String(), err)
			}
			for _, secret := range []string{"code", "Code", "owner_user_id", "platform_account", "hub_user_id", "user_id", "preview", "result", "app_id"} {
				if _, ok := page.Records[0][secret]; ok {
					t.Fatalf("exposed %s", secret)
				}
			}
		}
		owner = "a"
		if got = call("/api/v1/admin/subscription/hub-redemptions"); got.Code != 200 {
			t.Fatalf("admin=%d %s", got.Code, got.Body.String())
		}
		owner = ""
		if got = call("/api/v1/subscription/hub-redemptions"); got.Code != 401 {
			t.Fatalf("anonymous=%d", got.Code)
		}
	}
}
