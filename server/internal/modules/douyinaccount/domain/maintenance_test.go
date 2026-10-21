package domain

import (
	"testing"
	"time"
)

func TestMaintenanceWaitsForBothTimeAndSuccessfulLogin(t *testing.T) {
	start := time.Date(2026, 10, 21, 2, 0, 0, 0, time.UTC)
	s := MaintenanceState{Stage: "first", StartedAt: start, LastLoginAt: &start}
	if v := s.View(start); v.State != "suggested" || v.DueAt == nil || !v.DueAt.Equal(start.Add(24*time.Hour)) {
		t.Fatalf("initial=%+v", v)
	}
	s = s.RecordLogin(start.Add(5 * time.Hour))
	if v := s.View(start.Add(23 * time.Hour)); v.Stage != "first" || v.State != "completed" || v.DueAt != nil {
		t.Fatalf("early completion=%+v", v)
	}
	if v := s.View(start.Add(24 * time.Hour)); v.Stage != "second" || v.State != "suggested" || !v.DueAt.Equal(start.Add(6*24*time.Hour)) {
		t.Fatalf("second=%+v", v)
	}
	s = s.RecordLogin(start.Add(3 * 24 * time.Hour))
	if v := s.View(start.Add(5 * 24 * time.Hour)); v.Stage != "second" || v.State != "completed" || v.DueAt != nil {
		t.Fatalf("second complete=%+v", v)
	}
	if v := s.View(start.Add(6 * 24 * time.Hour)); v.Stage != "routine" || v.State != "quiet" || v.DueAt != nil {
		t.Fatalf("routine=%+v", v)
	}
	last := *s.LastLoginAt
	for _, tc := range []struct {
		after time.Duration
		want  string
	}{{27*24*time.Hour - time.Millisecond, "quiet"}, {27 * 24 * time.Hour, "suggested"}, {30 * 24 * time.Hour, "overdue"}} {
		if v := s.View(last.Add(tc.after)); v.State != tc.want {
			t.Fatalf("after=%s got=%+v", tc.after, v)
		}
	}
	s = s.RecordLogin(last.Add(31 * 24 * time.Hour))
	if v := s.View(*s.LastLoginAt); v.Stage != "routine" || v.State != "quiet" || v.DueAt != nil {
		t.Fatalf("routine renewal=%+v", v)
	}
}

func TestMaintenanceOverdueDoesNotSkipUncompletedStages(t *testing.T) {
	start := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	s := MaintenanceState{Stage: "first", StartedAt: start}
	later := start.Add(40 * 24 * time.Hour)
	if v := s.View(later); v.Stage != "first" || v.State != "overdue" {
		t.Fatalf("skipped=%+v", v)
	}
	s = s.RecordLogin(later)
	if v := s.View(later); v.Stage != "second" || v.State != "suggested" || !v.DueAt.Equal(later.Add(5*24*time.Hour)) {
		t.Fatalf("late first login=%+v", v)
	}
	if v := s.View(later.Add(10 * 24 * time.Hour)); v.Stage != "second" || v.State != "overdue" {
		t.Fatalf("skipped second=%+v", v)
	}
	s = s.RecordLogin(later.Add(10 * 24 * time.Hour))
	if v := s.View(*s.LastLoginAt); v.Stage != "routine" || v.State != "quiet" {
		t.Fatalf("late second=%+v", v)
	}
}

func TestRoutineUnknownHistoryDoesNotInventLoginDate(t *testing.T) {
	v := (MaintenanceState{Stage: "routine"}).View(time.Now())
	if v.State != "unknown" || v.DueAt != nil || v.LastLoginAt != nil {
		t.Fatalf("unknown=%+v", v)
	}
}
