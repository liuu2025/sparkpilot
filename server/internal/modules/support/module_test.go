package support

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sparkpilot/server/internal/platform/database"
	"testing"
)

func TestContactManagementStartsEmptyAndAcceptsDynamicContact(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
	  ('user','100001','user','s','h'),('admin','100000','admin','s','h')`); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, db, func(*http.Request) (string, bool) { return "user", true }, func(*http.Request) (string, bool) { return "admin", true })

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/support/contacts", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body.String())
	}
	var list struct {
		Contacts []Contact `json:"contacts"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list.Contacts) != 0 {
		t.Fatalf("default contacts=%+v err=%v", list.Contacts, err)
	}

	invalid := httptest.NewRecorder()
	mux.ServeHTTP(invalid, httptest.NewRequest(http.MethodPost, "/api/v1/admin/support/contacts", bytes.NewBufferString(`{"kind":"wechat_group","title":"","summary":"","description":"","visible":true,"fields":[]}`)))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid status=%d body=%s", invalid.Code, invalid.Body.String())
	}

	created := httptest.NewRecorder()
	mux.ServeHTTP(created, httptest.NewRequest(http.MethodPost, "/api/v1/admin/support/contacts", bytes.NewBufferString(`{"kind":"wechat_group","title":"用户微信群","summary":"扫码加入","description":"群二维码会定期更新","visible":true,"fields":[{"label":"说明","value":"添加后请备注平台账号","button_label":"复制说明"}]}`)))
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/support/contacts", nil))
	if err = json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list.Contacts) != 1 || list.Contacts[0].Fields[0].Value != "添加后请备注平台账号" {
		t.Fatalf("dynamic contacts=%+v err=%v", list.Contacts, err)
	}
}
