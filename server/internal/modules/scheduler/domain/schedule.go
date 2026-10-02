package domain

import (
	"fmt"
	"sort"
	"time"
)

func NextOccurrences(now time.Time, timezone string, scheduleTimes []string, count int) ([]time.Time, error) {
	return nextOccurrences(now, timezone, scheduleTimes, count, 0, len(scheduleTimes))
}

// NextEligibleOccurrences returns the next schedule times that can still use a
// daily scheduled-run slot. Slots already used today are not restored when the
// configured schedule times change; future local dates start with a fresh
// daily allowance.
func NextEligibleOccurrences(now time.Time, timezone string, scheduleTimes []string, count, usedToday, dailyLimit int) ([]time.Time, error) {
	return nextOccurrences(now, timezone, scheduleTimes, count, usedToday, dailyLimit)
}

func nextOccurrences(now time.Time, timezone string, scheduleTimes []string, count, usedToday, dailyLimit int) ([]time.Time, error) {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, err
	}
	if count < 1 || len(scheduleTimes) == 0 || dailyLimit < 1 {
		return []time.Time{}, nil
	}
	minutes := make([]int, 0, len(scheduleTimes))
	for _, value := range scheduleTimes {
		parsed, parseErr := time.Parse("15:04", value)
		if parseErr != nil || parsed.Format("15:04") != value {
			return nil, fmt.Errorf("invalid schedule time %q", value)
		}
		minutes = append(minutes, parsed.Hour()*60+parsed.Minute())
	}
	sort.Ints(minutes)
	localNow := now.In(location)
	result := make([]time.Time, 0, count)
	for dayOffset := 0; len(result) < count; dayOffset++ {
		day := localNow.AddDate(0, 0, dayOffset)
		available := dailyLimit
		if dayOffset == 0 {
			available -= usedToday
			if available < 0 {
				available = 0
			}
		}
		for _, minute := range minutes {
			if available == 0 {
				break
			}
			candidate := time.Date(day.Year(), day.Month(), day.Day(), minute/60, minute%60, 0, 0, location)
			if candidate.Before(localNow) {
				continue
			}
			result = append(result, candidate.UTC())
			available--
			if len(result) == count {
				break
			}
		}
	}
	return result, nil
}
