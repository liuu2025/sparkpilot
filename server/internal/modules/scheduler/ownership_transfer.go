package scheduler

import (
	"database/sql"
	"time"
)

// ApplyOwnershipTransfer cancels work that has not started. A running job is
// deliberately left alone because it may already have submitted a message.
func ApplyOwnershipTransfer(tx *sql.Tx, douyinUID, previousOwner, newOwner string, now time.Time) error {
	_, err := tx.Exec(`UPDATE execution_queue SET status='cancelled',finished_at=?,heartbeat_at=?,
      failure_message='抖音号管理权已转移，尚未开始的任务已取消'
      WHERE douyin_uid=? AND owner_user_id=? AND status='queued'`,
		now.UTC().UnixMilli(), now.UTC().UnixMilli(), douyinUID, previousOwner)
	return err
}
