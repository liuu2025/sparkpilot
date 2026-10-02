package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"testing"
)

func TestPublishIsPrivateAndComplete(t *testing.T) {
	root := t.TempDir()
	r := Repository{DataDir: filepath.Join(root, "data"), SharedDir: filepath.Join(root, "shared")}
	state := []byte(`{"cookies":[],"origins":[]}`)
	if err := r.Save(domain.WithOwner(context.Background(), "owner"), domain.Identity{UID: "../../unsafe", DouyinID: "display", Nickname: "nick"}, state); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "shared", "storage-state.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Windows does not expose POSIX permission bits through os.FileMode. The
	// production container is Linux, where this assertion remains mandatory.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("credentials are not private")
	}
	actual, _ := os.ReadFile(path)
	if string(actual) != string(state) || !json.Valid(actual) {
		t.Fatal("invalid credential snapshot")
	}
	files, _ := os.ReadDir(filepath.Join(root, "data", "accounts"))
	if err := r.Save(domain.WithOwner(context.Background(), "another-user"), domain.Identity{UID: "../../unsafe", DouyinID: "display", Nickname: "nick"}, state); err != nil {
		t.Fatalf("verified ownership transfer failed: %v", err)
	}
	if len(files) != 1 {
		t.Fatal("account record missing")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r.Save(ctx, domain.Identity{}, nil) == nil {
		t.Fatal("cancel ignored")
	}
	actual, _ = os.ReadFile(path)
	if string(actual) != string(state) {
		t.Fatal("cancellation overwrote active credentials")
	}
}
