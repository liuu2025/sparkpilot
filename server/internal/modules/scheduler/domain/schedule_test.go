package domain

import (
	"testing"
	"time"
)

func TestNextOccurrencesCrossesDay(t *testing.T) {
	location, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 9, 28, 23, 30, 0, 0, location)
	occurrences, err := NextOccurrences(now, "Asia/Shanghai", []string{"08:00", "20:00"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(occurrences) != 2 || occurrences[0].In(location).Format("2006-01-02 15:04") != "2026-09-29 08:00" ||
		occurrences[1].In(location).Format("2006-01-02 15:04") != "2026-09-29 20:00" {
		t.Fatalf("unexpected occurrences: %v", occurrences)
	}
}

func TestNextOccurrencesIncludesCurrentMinute(t *testing.T) {
	location, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 9, 28, 11, 11, 0, 0, location)
	occurrences, err := NextOccurrences(now, "Asia/Shanghai", []string{"11:11"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := occurrences[0].In(location).Format("2006-01-02 15:04"); got != "2026-09-28 11:11" {
		t.Fatalf("first occurrence=%s", got)
	}
}

func TestNextEligibleOccurrencesSkipsTodayWhenDailyLimitReached(t *testing.T) {
	location, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 10, 2, 22, 48, 0, 0, location)
	occurrences, err := NextEligibleOccurrences(now, "Asia/Shanghai", []string{"22:50"}, 2, 2, DailyScheduledRunLimit)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-10-03 22:50", "2026-10-04 22:50"}
	for index, expected := range want {
		if got := occurrences[index].In(location).Format("2006-01-02 15:04"); got != expected {
			t.Fatalf("occurrence[%d]=%s want %s", index, got, expected)
		}
	}
}

func TestNextEligibleOccurrencesUsesOnlyRemainingSlotToday(t *testing.T) {
	location, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 10, 2, 10, 0, 0, 0, location)
	occurrences, err := NextEligibleOccurrences(now, "Asia/Shanghai", []string{"11:00", "22:50"}, 2, 1, DailyScheduledRunLimit)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-10-02 11:00", "2026-10-03 11:00"}
	for index, expected := range want {
		if got := occurrences[index].In(location).Format("2006-01-02 15:04"); got != expected {
			t.Fatalf("occurrence[%d]=%s want %s", index, got, expected)
		}
	}
}
