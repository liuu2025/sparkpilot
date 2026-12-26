package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"time"
)

// Async progress may lag behind the worker's committed reservation or intent.
func (r RunRepository) CanRestart(runID string) (bool, error) {
	var safe bool
	err := r.DB.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM quota_reservations WHERE run_id=?)
	  AND NOT EXISTS(SELECT 1 FROM quota_send_attempts WHERE run_id=?)`, runID, runID).Scan(&safe)
	return safe, err
}

// RecoverInterrupted runs only in the parent at startup, before workers start.
// Runs are stopped rather than replayed. Save atomically settles their credits.
func (r RunRepository) RecoverInterrupted(now time.Time) error {
	rows, err := r.DB.Query(`SELECT id,owner_user_id,douyin_uid,mode,source,created_at,payload_json FROM automation_runs
	  WHERE status NOT IN ('completed','completed_with_errors','aborted')`)
	if err != nil {
		return err
	}
	var runs []domain.Run
	for rows.Next() {
		var run domain.Run
		var id, owner, uid, mode, source string
		var created int64
		var payload []byte
		if err = rows.Scan(&id, &owner, &uid, &mode, &source, &created, &payload); err != nil {
			rows.Close()
			return err
		}
		if err = json.Unmarshal(payload, &run); err != nil {
			rows.Close()
			return err
		}
		run.ID, run.OwnerID, run.DouyinUID, run.Mode, run.Source = id, owner, uid, mode, source
		run.CreatedAt = time.UnixMilli(created).UTC()
		runs = append(runs, run)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, run := range runs {
		if len(run.Targets) == 0 {
			if targets, loadErr := loadRunTargets(r.DB, run.ID); loadErr == nil {
				run.Targets = targets
			}
		}
		run.Status, run.FinishedAt = domain.RunAborted, &now
		run.Errors = append(run.Errors, domain.ErrorRecord{Code: "service_restarted", Message: "服务重启，任务已终止且不会自动补发；额度按持久发送记录结算", Phase: domain.PhaseCleanup, OccurredAt: now})
		if err = r.Save(run); err != nil {
			return err
		}
	}
	return nil
}

func reconcileSendJournal(tx *sql.Tx, run *domain.Run) error {
	var version, requested, selected int
	err := tx.QueryRow(`SELECT settlement_version,requested_count,selected_count FROM quota_reservations WHERE run_id=?`, run.ID).Scan(&version, &requested, &selected)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	rows, err := tx.Query(`SELECT conversation_id,outcome,updated_at FROM quota_send_attempts WHERE run_id=?`, run.ID)
	if err != nil {
		return err
	}
	indices := make(map[string]int)
	for i := range run.Targets {
		indices[run.Targets[i].ConversationID] = i
	}
	journalCount := 0
	for rows.Next() {
		var id, outcome string
		var millis int64
		if err = rows.Scan(&id, &outcome, &millis); err != nil {
			rows.Close()
			return err
		}
		journalCount++
		index, ok := indices[id]
		if !ok {
			index = len(run.Targets)
			indices[id] = index
			run.Targets = append(run.Targets, domain.Target{ConversationID: id, SnapshotIndex: -1})
		}
		target := &run.Targets[index]
		at := time.UnixMilli(millis).UTC()
		target.UpdatedAt = at
		target.SendAttempts = max(1, target.SendAttempts)
		switch outcome {
		case "sent":
			target.Status, target.SentAt = domain.TargetSent, &at
		case "not_sent":
			if !target.Status.Terminal() || target.Status == domain.TargetSent || target.Status == domain.TargetSendUnknown {
				target.Status = domain.TargetSendFailed
			}
		default:
			target.Status = domain.TargetSendUnknown
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	// Historical runs without the journal keep their original report payload.
	if version == 0 && journalCount == 0 {
		return nil
	}
	if version == 1 {
		run.SnapshotTargetCount, run.SelectedTargetCount = requested, selected
	}
	run.VerifiedCount, run.FailedCount, run.UnknownCount, run.PendingCount, run.SkippedDailyLimitCount = 0, 0, 0, 0, 0
	for i := range run.Targets {
		target := &run.Targets[i]
		if !target.Status.Terminal() {
			if target.Status == domain.TargetSending {
				target.Status = domain.TargetSendUnknown
			} else {
				target.Status = domain.TargetTaskTimeout
			}
		}
		switch target.Status {
		case domain.TargetSent, domain.TargetDryRunVerified:
			run.VerifiedCount++
		case domain.TargetSendUnknown:
			run.UnknownCount++
		case domain.TargetSkippedDailyLimit:
			run.SkippedDailyLimitCount++
		default:
			run.FailedCount++
		}
	}
	return nil
}
