package support

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sparkpilot/server/internal/platform/database"
	"testing"
)

func TestContactImagesRemainAdministratorManagedAcrossRestart(t *testing.T) {
	path := t.TempDir() + "/app.sqlite"
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow(`SELECT COUNT(*) FROM support_contacts`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("new database contains contacts: count=%d err=%v", count, err)
	}
	var picture bytes.Buffer
	if err = png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('admin','100000','admin','s','h');
	  INSERT INTO support_contacts(id,kind,title,visible,sort_order,created_at,updated_at)
	  VALUES(1,'qq_group','Synthetic existing image',1,10,1,1),(2,'qq_group','Synthetic empty image',1,20,1,1)`); err != nil {
		t.Fatal(err)
	}
	// Legacy records can have no editor. Starting the module must not fill or
	// overwrite either image, and reopening the DB must preserve uploaded bytes.
	if _, err = db.Exec(`UPDATE support_contacts SET image_data=?,image_mime='image/png' WHERE id=1`, picture.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mux := http.NewServeMux()
	Register(mux, db, func(*http.Request) (string, bool) { return "admin", true }, func(*http.Request) (string, bool) { return "admin", true })
	request := func(method, path string, data []byte) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(data)))
		return w
	}
	if w := request("GET", "/api/v1/support/contacts/1/image", nil); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), picture.Bytes()) {
		t.Fatal("existing image changed on restart")
	}
	if w := request("GET", "/api/v1/support/contacts/2/image", nil); w.Code != 404 {
		t.Fatal("empty contact received an automatic image")
	}
	if w := request("PUT", "/api/v1/admin/support/contacts/2/image", picture.Bytes()); w.Code != 200 {
		t.Fatalf("upload failed: %d %s", w.Code, w.Body.String())
	}
	if w := request("GET", "/api/v1/support/contacts/2/image", nil); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), picture.Bytes()) {
		t.Fatal("uploaded image unavailable")
	}
	if _, err = db.Exec(`UPDATE support_contacts SET visible=0 WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if w := request("GET", "/api/v1/support/contacts/2/image", nil); w.Code != 404 {
		t.Fatal("hidden image exposed")
	}
	if w := request("DELETE", "/api/v1/admin/support/contacts/2/image", nil); w.Code != http.StatusNoContent {
		t.Fatal("image deletion failed")
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM support_contacts WHERE id=2 AND image_data IS NULL`).Scan(&count); err != nil || count != 1 {
		t.Fatal("image deletion did not persist")
	}
}
