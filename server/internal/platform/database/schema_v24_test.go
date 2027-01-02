package database

import (
	"path/filepath"
	"testing"
)

func TestSchemaV24Migration(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	var version int
	if err = db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	if version < 24 {
		t.Fatalf("expected schema version >= 24, got %d", version)
	}

	if _, err = db.Exec(`INSERT INTO official_emojis(name,image_path,source_url,enabled,available,duplicate,sort_order,synced_at)
	  VALUES('比心','abc.webp','https://example.com/1.webp',1,1,0,0,1000)`); err != nil {
		t.Fatalf("insert official emoji: %v", err)
	}
	var count int
	if err = db.QueryRow(`SELECT COUNT(*) FROM official_emojis WHERE name='比心'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected 1 emoji, got %d (err=%v)", count, err)
	}
}
