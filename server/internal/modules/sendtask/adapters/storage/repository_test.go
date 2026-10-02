package storage

import (
	"sparkpilot/server/internal/modules/sendtask/domain"
	"testing"
)

func TestRunOwnership(t *testing.T) {
	repository := RunRepository{DataDir: t.TempDir()}
	run := domain.Run{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", OwnerID: "owner-a"}
	if err := repository.Save(run); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Get("owner-a", run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Get("owner-b", run.ID); err == nil {
		t.Fatal("another owner loaded run")
	}
}
