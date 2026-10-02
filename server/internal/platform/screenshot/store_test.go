package screenshot

import (
	"bytes"
	"testing"
)

func TestOwnerIsolation(t *testing.T) {
	store := Store{Root: t.TempDir()}
	id, err := store.Save("owner-a", []byte("png"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := store.Open("owner-a", id)
	if err != nil || !bytes.Equal(data, []byte("png")) {
		t.Fatalf("open own screenshot: %q %v", data, err)
	}
	if _, err = store.Open("owner-b", id); err == nil {
		t.Fatal("another owner read screenshot")
	}
}
