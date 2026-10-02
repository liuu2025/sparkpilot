package application

import (
	"sparkpilot/server/internal/modules/sendtask/domain"
	"testing"
	"time"
)

func TestRunDisplayIDUsesBusinessTimezone(t *testing.T) {
	run := domain.Run{
		ID:        "abcdef012345",
		CreatedAt: time.Date(2026, 9, 27, 16, 10, 0, 0, time.UTC),
		Targets:   []domain.Target{},
	}
	got := publicRun(run).DisplayID
	if got != "R-20260928-ABCDEF" {
		t.Fatalf("display id=%s", got)
	}
}
