package screenshot

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sparkpilot/server/internal/platform/database"
	"strings"
	"testing"
	"time"
)

func TestScreenshotHTTPHeadersAndJPEGDetection(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash,status,auth_method,account_lifecycle_no)
	  VALUES('owner-1','100001','user','salt','hash','active','external',1)`); err != nil {
		t.Fatal(err)
	}
	store := Store{DB: db, Root: t.TempDir(), Retention: 24 * time.Hour}
	jpegBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F'}
	id, err := store.Save("owner-1", jpegBytes)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	store.RegisterHTTP(mux,
		func(*http.Request) (string, bool) { return "owner-1", true },
		nil,
	)

	req := httptest.NewRequest("GET", "/api/v1/error-screenshots/"+id, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("content-type=%q, want image/jpeg", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, max-age=86400, immutable" {
		t.Fatalf("cache-control=%q", cc)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" || rec.Header().Get("Content-Length") != "10" {
		t.Fatalf("missing etag/content-length: %v", rec.Header())
	}

	condReq := httptest.NewRequest("GET", "/api/v1/error-screenshots/"+id, nil)
	condReq.Header.Set("If-None-Match", etag)
	condRec := httptest.NewRecorder()
	mux.ServeHTTP(condRec, condReq)
	if condRec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for matching ETag, got %d", condRec.Code)
	}

	// Verify EXPLAIN QUERY PLAN uses the v22 partial indexes instead of full scans.
	rows, err := db.Query(`EXPLAIN QUERY PLAN SELECT s.relative_path,s.expires_at FROM error_screenshots s
	  JOIN platform_users current_user ON current_user.id='owner-1'
	  WHERE s.id=? AND s.deleted_at IS NULL AND current_user.cancelled_at IS NULL
	    AND s.owner_user_id=current_user.id AND s.owner_lifecycle_no=current_user.account_lifecycle_no AND (
	    (s.owner_user_id='owner-1'
	     AND NOT EXISTS(SELECT 1 FROM automation_errors e WHERE e.screenshot_id=s.id)
	     AND NOT EXISTS(SELECT 1 FROM douyin_accounts c WHERE c.credential_screenshot_id=s.id))
	  )`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var a, b, c int
		var detail string
		if err = rows.Scan(&a, &b, &c, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + "\n")
	}
	planText := plan.String()
	if !strings.Contains(planText, "automation_errors_screenshot_idx") || !strings.Contains(planText, "douyin_accounts_cred_screenshot_idx") {
		t.Fatalf("expected partial screenshot indexes in query plan, got:\n%s", planText)
	}
}
