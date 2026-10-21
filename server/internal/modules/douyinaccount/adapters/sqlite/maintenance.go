package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"time"
)

func recordSuccessfulLogin(tx *sql.Tx, snapshot domain.Snapshot) error {
	if snapshot.Identity == nil {
		return errors.New("successful login identity missing")
	}
	var binding int64
	if err := tx.QueryRow(`SELECT b.id FROM douyin_bindings b JOIN platform_users u ON u.id=b.owner_user_id
	  JOIN douyin_accounts a ON a.uid=b.douyin_uid WHERE b.douyin_uid=? AND b.owner_user_id=?
	    AND b.owner_lifecycle_no=u.account_lifecycle_no AND b.ended_at IS NULL
	    AND u.cancelled_at IS NULL AND a.active=1 AND a.owner_user_id=u.id`, snapshot.Identity.UID, snapshot.OwnerID).Scan(&binding); err != nil {
		return err
	}
	var state domain.MaintenanceState
	var started int64
	var completed, last sql.NullInt64
	err := tx.QueryRow(`SELECT stage,started_at,completed_at,last_login_at FROM douyin_login_maintenance WHERE binding_id=?`, binding).Scan(&state.Stage, &started, &completed, &last)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.Exec(`INSERT INTO douyin_login_maintenance(binding_id,stage,started_at,last_login_at) VALUES(?,'first',?,?)`, binding, snapshot.UpdatedAt.UnixMilli(), snapshot.UpdatedAt.UnixMilli())
		return err
	}
	if err != nil {
		return err
	}
	state.StartedAt = time.UnixMilli(started)
	state.CompletedAt = nullableTime(completed)
	state.LastLoginAt = nullableTime(last)
	// Older delayed snapshots cannot move the maintenance clock backwards.
	if state.LastLoginAt != nil && !snapshot.UpdatedAt.After(*state.LastLoginAt) {
		return nil
	}
	state = state.RecordLogin(snapshot.UpdatedAt)
	var completedValue any
	if state.CompletedAt != nil {
		completedValue = state.CompletedAt.UnixMilli()
	}
	_, err = tx.Exec(`UPDATE douyin_login_maintenance SET stage=?,started_at=?,completed_at=?,last_login_at=? WHERE binding_id=?`, state.Stage, state.StartedAt.UnixMilli(), completedValue, state.LastLoginAt.UnixMilli(), binding)
	return err
}

func (r Repository) LoginMaintenance(owner, uid string, now time.Time) (*domain.LoginMaintenance, error) {
	var state domain.MaintenanceState
	var started int64
	var completed, last sql.NullInt64
	err := r.DB.QueryRow(`SELECT m.stage,m.started_at,m.completed_at,m.last_login_at FROM douyin_login_maintenance m
	  JOIN douyin_bindings b ON b.id=m.binding_id JOIN platform_users u ON u.id=b.owner_user_id
	  WHERE b.douyin_uid=? AND b.owner_user_id=? AND b.ended_at IS NULL
	    AND b.owner_lifecycle_no=u.account_lifecycle_no AND u.cancelled_at IS NULL`, uid, owner).Scan(&state.Stage, &started, &completed, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	state.StartedAt = time.UnixMilli(started)
	state.CompletedAt = nullableTime(completed)
	state.LastLoginAt = nullableTime(last)
	view := state.View(now)
	var processing bool
	if err = r.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM douyin_login_attempts l JOIN platform_users u ON u.id=l.owner_user_id
	  WHERE l.owner_user_id=? AND l.owner_lifecycle_no=u.account_lifecycle_no AND l.expected_uid=?
	    AND l.status NOT IN ('logged_in','failed','cancelled','expired'))`, owner, uid).Scan(&processing); err != nil {
		return nil, err
	}
	if processing {
		view.State = "processing"
		view.DueAt = nil
	}
	return &view, nil
}
