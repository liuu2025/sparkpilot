package support

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func TestSupportUnreadFollowsPublishedContentAndAccountLifecycle(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('u','100001','user','s','h'),('v','100002','user','s','h'),('admin','100000','admin','s','h')`); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, db, func(r *http.Request) (string, bool) {
		// Match real authentication: resolving an owner also needs a DB connection.
		var owner string
		err := db.QueryRowContext(r.Context(), `SELECT id FROM platform_users WHERE id=?`, r.Header.Get("Test-Owner")).Scan(&owner)
		return owner, err == nil
	}, func(*http.Request) (string, bool) { return "admin", true })
	request := func(owner, method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var data []byte
		if body != nil {
			data, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(data))
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		r.Header.Set("Test-Owner", owner)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	meta := func(owner string) updates {
		t.Helper()
		w := request(owner, "GET", "/api/v1/support/updates", nil)
		var result updates
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("meta %d %s", w.Code, w.Body.String())
		}
		return result
	}
	read := func(owner string, revision int64) updates {
		t.Helper()
		w := request(owner, "POST", "/api/v1/support/read", map[string]int64{"revision": revision})
		var result updates
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("read %d %s", w.Code, w.Body.String())
		}
		return result
	}
	if meta("u").Unread {
		t.Fatal("empty installation should not contain published author contacts")
	}
	if w := request("admin", "POST", "/api/v1/admin/support/contacts", input{Kind: "other", Title: "Synthetic help", Visible: true}); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	initial := meta("u")
	if !initial.Unread {
		t.Fatal("initial public help missing indicator")
	}
	w := request("u", "GET", "/api/v1/support/contacts", nil)
	var loaded struct {
		Contacts []Contact `json:"contacts"`
		Revision int64     `json:"revision"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &loaded) != nil {
		t.Fatal(w.Body.String())
	}
	if !meta("u").Unread {
		t.Fatal("GET marked content read")
	}
	if state := read("u", loaded.Revision); state.Unread {
		t.Fatal("read did not clear indicator")
	}
	if meta("u").Unread || !meta("v").Unread {
		t.Fatal("read not shared across devices or leaked to another user")
	}
	contact := loaded.Contacts[0]
	in := input{Kind: contact.Kind, Title: contact.Title, Summary: contact.Summary, Description: contact.Description, Visible: true, Fields: contact.Fields}
	if w = request("admin", "PUT", "/api/v1/admin/support/contacts/1", in); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if state := meta("u"); state.Unread || state.Revision != initial.Revision {
		t.Fatalf("identical save republished: %+v", state)
	}
	in.Description = "new published help"
	if w = request("admin", "PUT", "/api/v1/admin/support/contacts/1", in); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	newer := meta("u")
	if !newer.Unread || newer.Revision <= initial.Revision {
		t.Fatal("content edit did not publish")
	}
	if state := read("u", loaded.Revision); !state.Unread {
		t.Fatal("reading old snapshot cleared new publication")
	}
	if state := read("u", newer.Revision); state.Unread {
		t.Fatal("new version not acknowledged")
	}
	read("u", loaded.Revision)
	if meta("u").Unread {
		t.Fatal("late read response regressed acknowledgement")
	}
	if w = request("u", "POST", "/api/v1/support/read", map[string]int64{"revision": newer.Revision + 100}); w.Code != 400 {
		t.Fatal("accepted future version")
	}
	// Sorting and hidden drafts do not notify; revealing them does.
	if _, err = db.Exec(`UPDATE support_contacts SET sort_order=sort_order+1 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if meta("u").Unread {
		t.Fatal("sorting generated indicator")
	}
	in.Visible = false
	if w = request("admin", "PUT", "/api/v1/admin/support/contacts/1", in); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	in.Description = "hidden draft"
	if w = request("admin", "PUT", "/api/v1/admin/support/contacts/1", in); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if meta("u").Unread {
		t.Fatal("hidden content generated indicator")
	}
	in.Visible = true
	if w = request("admin", "PUT", "/api/v1/admin/support/contacts/1", in); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if !meta("u").Unread {
		t.Fatal("revealed content did not notify")
	}
	read("u", meta("u").Revision)
	if _, err = db.Exec(`INSERT INTO platform_account_lifecycles(user_id,lifecycle_no,started_at) VALUES('u',2,1); UPDATE platform_users SET account_lifecycle_no=2 WHERE id='u'`); err != nil {
		t.Fatal(err)
	}
	if !meta("u").Unread {
		t.Fatal("new registration cycle inherited read state")
	}
}
