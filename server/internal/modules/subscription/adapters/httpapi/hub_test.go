package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	cardhub "sparkpilot/server/internal/modules/subscription/adapters/hub"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"sparkpilot/server/internal/platform/database"
	"strings"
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

type pastePreviewHub struct{ codes []string }

func (h *pastePreviewHub) Preview(code string) (domain.HubPreview, error) {
	h.codes = append(h.codes, code)
	return domain.HubPreview{}, &cardhub.Error{Status: 404, Code: "card_not_found"}
}
func (*pastePreviewHub) Redeem(domain.HubRedemption) (domain.HubResult, error) {
	panic("a nonexistent preview card must never be redeemed")
}
func (*pastePreviewHub) Result(domain.HubRedemption) (domain.HubResult, error) {
	panic("no recovery work expected")
}

func TestHubPasteHTTPValidationAndEscapedUnicode(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('u','100001','user','','')`); err != nil {
		t.Fatal(err)
	}
	repo := subscriptionsqlite.Repository{DB: db, CodeKey: make([]byte, 32)}
	const card = "SH-ABCDEF-GHIJKL-MNOPQR-STUV27"
	tests := []struct {
		name, text, raw, message, preview string
		status                            int
	}{
		{name: "multiple", text: card + "\nSH-ZYXWVU-TSRQPO-NMLKJI-HGFED2", status: 400, message: "保留一张"},
		{name: "message only", text: "祝你生活愉快！", status: 400, message: "只粘贴完整卡密"},
		{name: "raw too long", text: strings.Repeat("祝", 4097), status: 400, message: "4096"},
		{name: "code too long", text: strings.Repeat("A", 101), status: 400, message: "100字节"},
		{name: "glued", text: "说明：" + card + "X", status: 400, message: "只粘贴完整卡密"},
		{name: "escaped unicode exceeds old body limit", raw: `{"code":"` + strings.Repeat(`\u795d`, 3000) + `\n` + card + `"}`, status: 200, preview: "SHABCDEFGHIJKLMNOPQRSTUV27"},
		{name: "unknown pure format", text: "future_1234.ABCD", status: 200, preview: "FUTURE_1234.ABCD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &pastePreviewHub{}
			service := application.New(repo)
			service.Center = &application.CardCenter{Store: repo, Hub: f, AppID: "app"}
			mux := http.NewServeMux()
			NewHandler(service, func(*http.Request) (string, bool) { return "u", true }).Register(mux)
			body := tt.raw
			if body == "" {
				b, err := json.Marshal(map[string]string{"code": tt.text})
				if err != nil {
					t.Fatal(err)
				}
				body = string(b)
			}
			var before, after int
			_ = db.QueryRow(`SELECT COUNT(*) FROM hub_card_redemptions`).Scan(&before)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/subscription/hub-redemptions", strings.NewReader(body)))
			if w.Code != tt.status || (tt.message != "" && !strings.Contains(w.Body.String(), tt.message)) {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), card) || strings.Contains(w.Body.String(), "FUTURE_1234.ABCD") {
				t.Fatal("response echoed a full card")
			}
			if tt.preview != "" {
				if len(f.codes) != 1 || f.codes[0] != tt.preview {
					t.Fatal("message was not normalized before preview")
				}
			} else {
				_ = db.QueryRow(`SELECT COUNT(*) FROM hub_card_redemptions`).Scan(&after)
				if after != before || len(f.codes) != 0 {
					t.Fatal("invalid paste created a request or reached the hub")
				}
			}
		})
	}
}
