package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// BeginTargetSend commits before the browser may submit anything. A duplicate
// intent is rejected, since it might already have reached the remote server.
func (r Repository) BeginTargetSend(runID, conversationID string, at time.Time) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var allowed bool
	err = tx.QueryRow(`SELECT r.mode='send' AND r.status NOT IN ('completed','completed_with_errors','aborted')
	  AND NOT EXISTS(SELECT 1 FROM quota_settlements WHERE run_id=r.id)
	  AND (EXISTS(SELECT 1 FROM quota_reservations q WHERE q.run_id=r.id AND q.settlement_version=1
	    AND q.selected_count>(SELECT COUNT(*) FROM quota_send_attempts WHERE run_id=r.id))
	    OR (NOT EXISTS(SELECT 1 FROM quota_reservations WHERE run_id=r.id)
	      AND EXISTS(SELECT 1 FROM platform_users u WHERE u.id=r.owner_user_id AND u.role='admin')))
	  FROM automation_runs r WHERE r.id=?`, runID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed || conversationID == "" {
		return errors.New("send is not covered by an active quota reservation")
	}
	_, err = tx.Exec(`INSERT INTO quota_send_attempts(run_id,conversation_id,outcome,created_at,updated_at) VALUES(?,?,'sending',?,?)`, runID, conversationID, at.UnixMilli(), at.UnixMilli())
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r Repository) FinishTargetSend(runID, conversationID, outcome string, at time.Time) error {
	if outcome != "sent" && outcome != "not_sent" && outcome != "unknown" {
		return errors.New("invalid send outcome")
	}
	result, err := r.DB.Exec(`UPDATE quota_send_attempts SET outcome=?,updated_at=?
	  WHERE run_id=? AND conversation_id=? AND outcome IN ('sending',?)
	    AND NOT EXISTS(SELECT 1 FROM quota_settlements WHERE run_id=?)`, outcome, at.UnixMilli(), runID, conversationID, outcome, runID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return errors.New("send intent missing or already finalized")
	}
	return err
}

// SettleRunQuotaTx is called in the same transaction as the terminal run save.
// The journal, rather than asynchronous progress, determines what can be refunded.
func SettleRunQuotaTx(tx *sql.Tx, runID string, at time.Time) error {
	var owner, uid, day, model string
	var lifecycle, selected, free, permanent int
	err := tx.QueryRow(`SELECT q.owner_user_id,q.owner_lifecycle_no,q.douyin_uid,q.local_date,q.quota_model,
	  q.selected_count,q.free_used,q.permanent_used FROM quota_reservations q
	  JOIN automation_runs r ON r.id=q.run_id WHERE q.run_id=? AND q.settlement_version=1
	    AND r.status IN ('completed','completed_with_errors','aborted')
	    AND NOT EXISTS(SELECT 1 FROM quota_settlements WHERE run_id=q.run_id)`, runID).
		Scan(&owner, &lifecycle, &uid, &day, &model, &selected, &free, &permanent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var charged int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM quota_send_attempts WHERE run_id=? AND outcome<>'not_sent'`, runID).Scan(&charged); err != nil {
		return err
	}
	if charged > selected || free+permanent != selected {
		return fmt.Errorf("invalid quota settlement for run %s", runID)
	}
	// Keep charges on free credits first; release permanent credits first.
	freeKept := min(charged, free)
	freeRefund, permanentRefund := free-freeKept, permanent-(charged-freeKept)
	if freeRefund > 0 {
		var result sql.Result
		if model == "platform_account" {
			result, err = tx.Exec(`UPDATE platform_daily_target_usage SET selected_count=selected_count-?,updated_at=? WHERE owner_user_id=? AND owner_lifecycle_no=? AND local_date=? AND selected_count>=?`, freeRefund, at.UnixMilli(), owner, lifecycle, day, freeRefund)
		} else {
			result, err = tx.Exec(`UPDATE daily_target_usage SET selected_count=selected_count-?,updated_at=? WHERE owner_user_id=? AND douyin_uid=? AND local_date=? AND selected_count>=?`, freeRefund, at.UnixMilli(), owner, uid, day, freeRefund)
		}
		if err != nil {
			return err
		}
		n, countErr := result.RowsAffected()
		if countErr != nil {
			return countErr
		}
		if n != 1 {
			return errors.New("daily quota refund does not match reservation")
		}
	}
	if permanentRefund > 0 {
		var balance int
		if err = tx.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id=? AND owner_lifecycle_no=?`, owner, lifecycle).Scan(&balance); err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE permanent_quota_wallets SET balance=balance+?,updated_at=? WHERE owner_user_id=? AND owner_lifecycle_no=?`, permanentRefund, at.UnixMilli(), owner, lifecycle); err != nil {
			return err
		}
		// Positive run_reservation entries release the original reservation.
		if _, err = tx.Exec(`INSERT INTO permanent_quota_ledger(owner_user_id,owner_lifecycle_no,change_type,delta,balance_before,balance_after,run_id,douyin_uid,note,created_at)
		  VALUES(?,?,'run_reservation',?,?,?,?,?,'发送失败或未执行，返还预留额度',?)`, owner, lifecycle, permanentRefund, balance, balance+permanentRefund, runID, uid, at.UnixMilli()); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`INSERT INTO quota_settlements(run_id,charged_count,free_refunded,permanent_refunded,settled_at) VALUES(?,?,?,?,?)`, runID, charged, freeRefund, permanentRefund, at.UnixMilli())
	return err
}
