package database

import (
	"bytes"
	"database/sql"
	"testing"
)

func TestUpgradePreservesExistingContactsAndImages(t *testing.T) {
	path := t.TempDir() + "/upgrade.sqlite"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// Recreate a pre-v17 database, adding only synthetic operator-owned data.
	if _, err = db.Exec(`CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY,applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, item := range migrations {
		if item.version > 16 {
			break
		}
		for _, statement := range item.statements {
			if _, err = db.Exec(statement); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = db.Exec(`INSERT INTO schema_migrations VALUES(?,1)`, item.version); err != nil {
			t.Fatal(err)
		}
	}
	picture := []byte("synthetic-existing-image")
	if _, err = db.Exec(`INSERT INTO support_contacts(id,kind,title,image_data,image_mime,sort_order,created_at,updated_at)
	  VALUES(1,'qq_group','Synthetic operator contact',?,'image/png',10,1,1)`, picture); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO support_contact_fields(contact_id,label,value,sort_order) VALUES(1,'Example','synthetic-value',10)`); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var title, field string
	var stored []byte
	if err = db.QueryRow(`SELECT title,image_data FROM support_contacts WHERE id=1`).Scan(&title, &stored); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT value FROM support_contact_fields WHERE contact_id=1`).Scan(&field); err != nil {
		t.Fatal(err)
	}
	if title != "Synthetic operator contact" || !bytes.Equal(stored, picture) || field != "synthetic-value" {
		t.Fatal("upgrade modified operator contact data")
	}
}
