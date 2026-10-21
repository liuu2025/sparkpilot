package domain

import "time"

// MaintenanceState is advisory only; it never participates in send eligibility.
type MaintenanceState struct {
	Stage       string
	StartedAt   time.Time
	CompletedAt *time.Time
	LastLoginAt *time.Time
}

type LoginMaintenance struct {
	Stage       string     `json:"stage"`
	State       string     `json:"state"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	DueAt       *time.Time `json:"due_at,omitempty"`
}

func (s MaintenanceState) Advance(now time.Time) MaintenanceState {
	for s.Stage != "routine" && s.CompletedAt != nil {
		duration := 24 * time.Hour
		if s.Stage == "second" {
			duration = 5 * 24 * time.Hour
		}
		next := s.StartedAt.Add(duration)
		if s.CompletedAt.After(next) {
			next = *s.CompletedAt
		}
		if now.Before(next) {
			break
		}
		if s.Stage == "first" {
			s.Stage = "second"
		} else {
			s.Stage = "routine"
		}
		s.StartedAt, s.CompletedAt = next, nil
	}
	return s
}

func (s MaintenanceState) RecordLogin(at time.Time) MaintenanceState {
	s = s.Advance(at)
	if s.Stage != "routine" && s.CompletedAt == nil {
		completed := at
		s.CompletedAt = &completed
	}
	last := at
	s.LastLoginAt = &last
	return s.Advance(at)
}

func (s MaintenanceState) View(now time.Time) LoginMaintenance {
	s = s.Advance(now)
	v := LoginMaintenance{Stage: s.Stage, LastLoginAt: s.LastLoginAt}
	if s.Stage == "routine" {
		if s.LastLoginAt == nil {
			v.State = "unknown"
			return v
		}
		due := s.LastLoginAt.Add(30 * 24 * time.Hour)
		if now.Before(due.Add(-3 * 24 * time.Hour)) {
			v.State = "quiet"
			return v
		}
		v.DueAt = &due
		v.State = "suggested"
		if !now.Before(due) {
			v.State = "overdue"
		}
		return v
	}
	if s.CompletedAt != nil {
		v.State = "completed"
		return v
	}
	duration := 24 * time.Hour
	if s.Stage == "second" {
		duration = 5 * 24 * time.Hour
	}
	due := s.StartedAt.Add(duration)
	v.DueAt = &due
	v.State = "suggested"
	if !now.Before(due) {
		v.State = "overdue"
	}
	return v
}
