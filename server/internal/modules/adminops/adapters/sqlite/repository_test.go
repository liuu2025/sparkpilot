package sqlite

import (
	"sparkpilot/server/internal/modules/adminops/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
)

func TestListAuditAcceptsSQLiteTextJSON(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('admin','100000','admin','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json) VALUES('admin','test',json_object('ok',1))`); err != nil {
		t.Fatal(err)
	}
	page, err := (Repository{DB: db}).List("admin", domain.AuditFilter{Limit: 20})
	if err != nil || page.Total != 1 || string(page.Records[0].Details) != `{"ok":1}` {
		t.Fatalf("unexpected audit page: %#v %v", page, err)
	}
}
