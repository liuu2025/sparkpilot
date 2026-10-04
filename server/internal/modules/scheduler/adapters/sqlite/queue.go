package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"sparkpilot/server/internal/modules/scheduler/application"
	"sparkpilot/server/internal/modules/scheduler/domain"
	"strings"
	"time"
)

var (
	ErrAdminRequired = errors.New("administrator role required")
)

type QueueRepository struct{ DB *sql.DB }

type scheduleCandidate struct {
	ownerID, douyinUID, message, messageTimeFormat, timezone, role string
	includeTime                                                    bool
	first, second                                                  sql.NullInt64
}

func (r QueueRepository) EnqueueDueScheduled(now time.Time, grace time.Duration) (int, error) {
	rows, err := r.DB.Query(`SELECT a.owner_user_id,a.uid,s.message_text,s.include_real_time,s.message_time_format,s.timezone,
	  s.schedule_first_minute,s.schedule_second_minute,u.role FROM douyin_accounts a
      JOIN automation_settings s ON s.douyin_uid=a.uid
	  JOIN platform_users u ON u.id=a.owner_user_id
	  WHERE u.status='active' AND a.active=1 AND a.automatic_sending_enabled=1
	    AND a.credential_status NOT IN ('invalid','mismatch','checking')
	    AND trim(s.message_text)<>'' AND s.schedule_first_minute IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	var candidates []scheduleCandidate
	for rows.Next() {
		var item scheduleCandidate
		if err = rows.Scan(&item.ownerID, &item.douyinUID, &item.message, &item.includeTime, &item.messageTimeFormat, &item.timezone, &item.first, &item.second, &item.role); err != nil {
			rows.Close()
			return 0, err
		}
		if strings.TrimSpace(item.message) == "" {
			continue
		}
		candidates = append(candidates, item)
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	count := 0
	for _, item := range candidates {
		location, loadErr := time.LoadLocation(item.timezone)
		if loadErr != nil {
			return count, loadErr
		}
		localNow := now.In(location)
		for _, day := range []time.Time{localNow.AddDate(0, 0, -1), localNow} {
			for _, minute := range []sql.NullInt64{item.first, item.second} {
				if !minute.Valid {
					continue
				}
				scheduled := time.Date(day.Year(), day.Month(), day.Day(), int(minute.Int64)/60, int(minute.Int64)%60, 0, 0, location)
				if scheduled.After(now) {
					continue
				}
				if item.role != "admin" {
					var entitled bool
					if queryErr := r.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM package_entitlements
					  WHERE owner_user_id=? AND starts_at<=? AND expires_at>?)`, item.ownerID,
						scheduled.UTC().UnixMilli(), scheduled.UTC().UnixMilli()).Scan(&entitled); queryErr != nil {
						return count, queryErr
					}
					if !entitled {
						continue
					}
				}
				key := fmt.Sprintf("scheduled:%s:%s:%d", item.douyinUID, scheduled.Format("2006-01-02"), minute.Int64)
				var exists bool
				if queryErr := r.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM execution_queue WHERE occurrence_key=?)", key).Scan(&exists); queryErr != nil {
					return count, queryErr
				}
				if exists {
					continue
				}
				if now.Sub(scheduled) > grace {
					_, insertErr := r.DB.Exec(`INSERT OR IGNORE INTO execution_queue(
			  owner_user_id,douyin_uid,source,ready_at,scheduled_for,status,message_text,include_real_time,message_time_format,
			  timezone,occurrence_key,finished_at,failure_message) VALUES(?,?,?,?,?,'cancelled',?,?,?,?,?,?,?)`,
						item.ownerID, item.douyinUID, "scheduled", scheduled.UTC().UnixMilli(), scheduled.UTC().UnixMilli(),
						item.message, item.includeTime, item.messageTimeFormat, item.timezone, key, now.UTC().UnixMilli(), "服务停机或调度暂停超过十分钟，计划任务未补发")
					if insertErr != nil {
						return count, insertErr
					}
					continue
				}
				added, insertErr := r.enqueueScheduledWithinDailyLimit(item, scheduled, key, now)
				if insertErr != nil {
					return count, insertErr
				}
				if added {
					count++
				}
			}
		}
	}
	return count, nil
}

func (r QueueRepository) enqueueScheduledWithinDailyLimit(item scheduleCandidate, scheduled time.Time, key string, now time.Time) (bool, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var exists bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM execution_queue WHERE occurrence_key=?)", key).Scan(&exists); err != nil || exists {
		return false, err
	}
	dayStart := time.Date(scheduled.Year(), scheduled.Month(), scheduled.Day(), 0, 0, 0, 0, scheduled.Location())
	var used int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM execution_queue
	  WHERE douyin_uid=? AND source='scheduled' AND status<>'cancelled' AND scheduled_for>=? AND scheduled_for<?`,
		item.douyinUID, dayStart.UTC().UnixMilli(), dayStart.AddDate(0, 0, 1).UTC().UnixMilli()).Scan(&used); err != nil {
		return false, err
	}
	if used >= domain.DailyScheduledRunLimit {
		_, err = tx.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,scheduled_for,status,
		  message_text,include_real_time,message_time_format,timezone,occurrence_key,finished_at,failure_message)
		  VALUES(?,?,?,?,?,'cancelled',?,?,?,?,?,?,?)`, item.ownerID, item.douyinUID, "scheduled",
			scheduled.UTC().UnixMilli(), scheduled.UTC().UnixMilli(), item.message, item.includeTime, item.messageTimeFormat, item.timezone,
			key, now.UTC().UnixMilli(), "该抖音号今天的两次定时发送机会已用完，修改发送时间不会增加次数")
		if err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	_, err = tx.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,scheduled_for,
	  message_text,include_real_time,message_time_format,timezone,occurrence_key) VALUES(?,?,?,?,?,?,?,?,?,?)`, item.ownerID,
		item.douyinUID, "scheduled", scheduled.UTC().UnixMilli(), scheduled.UTC().UnixMilli(), item.message,
		item.includeTime, item.messageTimeFormat, item.timezone, key)
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (r QueueRepository) EnqueueTest(ownerID, douyinUID string, now time.Time) (domain.Job, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.Job{}, err
	}
	defer tx.Rollback()
	var role, message, messageTimeFormat, timezone, nickname, credentialStatus string
	var includeTime bool
	err = tx.QueryRow(`SELECT u.role,s.message_text,s.include_real_time,s.message_time_format,s.timezone,a.nickname,a.credential_status
      FROM platform_users u JOIN douyin_accounts a ON a.owner_user_id=u.id
      JOIN automation_settings s ON s.douyin_uid=a.uid
	  WHERE u.id=? AND u.status='active' AND a.uid=? AND a.active=1`, ownerID, douyinUID).Scan(&role, &message, &includeTime, &messageTimeFormat, &timezone, &nickname, &credentialStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Job{}, application.ErrAccountNotFound
	}
	if err != nil {
		return domain.Job{}, err
	}
	switch credentialStatus {
	case "invalid":
		return domain.Job{}, application.ErrCredentialInvalid
	case "mismatch":
		return domain.Job{}, application.ErrCredentialMismatch
	case "checking":
		return domain.Job{}, application.ErrCredentialChecking
	}
	if strings.TrimSpace(message) == "" {
		return domain.Job{}, application.ErrMessageEmpty
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return domain.Job{}, err
	}
	localDate := now.In(location).Format("2006-01-02")
	if role != "admin" {
		var used int
		err = tx.QueryRow(`SELECT used_count FROM daily_test_usage
          WHERE owner_user_id=? AND douyin_uid=? AND local_date=?`, ownerID, douyinUID, localDate).Scan(&used)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return domain.Job{}, err
		}
		if used >= domain.DailyTestRunLimit {
			return domain.Job{}, application.ErrDailyTestLimit
		}
		_, err = tx.Exec(`INSERT INTO daily_test_usage(owner_user_id,douyin_uid,local_date,used_count)
          VALUES(?,?,?,1) ON CONFLICT(owner_user_id,douyin_uid,local_date)
          DO UPDATE SET used_count=used_count+1,updated_at=unixepoch('subsec')*1000`, ownerID, douyinUID, localDate)
		if err != nil {
			return domain.Job{}, err
		}
	}
	result, err := tx.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,
		  message_text,include_real_time,message_time_format,timezone) VALUES(?,?,?,?,?,?,?,?)`, ownerID, douyinUID, "test",
		now.UTC().UnixMilli(), message, includeTime, messageTimeFormat, timezone)
	if err != nil {
		return domain.Job{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Job{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.Job{}, err
	}
	return domain.Job{ID: id, OwnerID: ownerID, DouyinUID: douyinUID, AccountNickname: nickname, Source: "test", ReadyAt: now.UTC(), CreatedAt: now.UTC(),
		Status: "queued", MessageText: message, IncludeRealTime: includeTime, MessageTimeFormat: messageTimeFormat, Timezone: timezone}, nil
}

func (r QueueRepository) DailyOperationUsage(ownerID, douyinUID string, at time.Time) (localDate string, scheduledUsed, testUsed int, admin bool, err error) {
	var role, timezone string
	err = r.DB.QueryRow(`SELECT u.role,s.timezone FROM platform_users u
	  JOIN douyin_accounts a ON a.owner_user_id=u.id JOIN automation_settings s ON s.douyin_uid=a.uid
	  WHERE u.id=? AND u.status='active' AND a.uid=? AND a.active=1`, ownerID, douyinUID).Scan(&role, &timezone)
	if errors.Is(err, sql.ErrNoRows) {
		err = application.ErrAccountNotFound
		return
	}
	if err != nil {
		return
	}
	location, loadErr := time.LoadLocation(timezone)
	if loadErr != nil {
		err = loadErr
		return
	}
	local := at.In(location)
	localDate = local.Format("2006-01-02")
	dayStart := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	err = r.DB.QueryRow(`SELECT COUNT(*) FROM execution_queue
	  WHERE douyin_uid=? AND source='scheduled' AND status<>'cancelled' AND scheduled_for>=? AND scheduled_for<?`,
		douyinUID, dayStart.UTC().UnixMilli(), dayStart.AddDate(0, 0, 1).UTC().UnixMilli()).Scan(&scheduledUsed)
	if err != nil {
		return
	}
	err = r.DB.QueryRow(`SELECT COALESCE((SELECT used_count FROM daily_test_usage
	  WHERE owner_user_id=? AND douyin_uid=? AND local_date=?),0)`, ownerID, douyinUID, localDate).Scan(&testUsed)
	admin = role == "admin"
	return
}

func (r QueueRepository) ClaimNext(now time.Time) (domain.Job, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.Job{}, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE execution_queue SET status='cancelled',finished_at=?,heartbeat_at=?,
	  failure_message=CASE
	    WHEN douyin_uid IN (SELECT uid FROM douyin_accounts WHERE credential_status='mismatch')
	      THEN '登录账号不匹配，任务未执行；请重新登录正确的抖音号'
	    ELSE '登录已失效，任务未执行；请重新登录抖音号'
	  END
	  WHERE status='queued' AND douyin_uid IN (
	    SELECT uid FROM douyin_accounts WHERE credential_status IN ('invalid','mismatch'))`,
		now.UTC().UnixMilli(), now.UTC().UnixMilli()); err != nil {
		return domain.Job{}, err
	}
	var job domain.Job
	var ready int64
	var scheduled sql.NullInt64
	err = tx.QueryRow(`SELECT q.id,q.owner_user_id,q.douyin_uid,q.source,q.ready_at,q.scheduled_for,
		  q.message_text,q.include_real_time,q.message_time_format,q.timezone FROM execution_queue q
      JOIN platform_users u ON u.id=q.owner_user_id JOIN douyin_accounts a ON a.uid=q.douyin_uid
	  WHERE q.status='queued' AND q.ready_at<=? AND u.status='active' AND a.active=1
	    AND a.credential_status NOT IN ('invalid','mismatch','checking')
      ORDER BY q.ready_at,u.created_seq,a.management_order,q.id LIMIT 1`, now.UTC().UnixMilli()).Scan(
		&job.ID, &job.OwnerID, &job.DouyinUID, &job.Source, &ready, &scheduled,
		&job.MessageText, &job.IncludeRealTime, &job.MessageTimeFormat, &job.Timezone)
	if errors.Is(err, sql.ErrNoRows) {
		if commitErr := tx.Commit(); commitErr != nil {
			return domain.Job{}, commitErr
		}
		return domain.Job{}, application.ErrQueueEmpty
	}
	if err != nil {
		return domain.Job{}, err
	}
	job.ReadyAt = time.UnixMilli(ready).UTC()
	if scheduled.Valid {
		value := time.UnixMilli(scheduled.Int64).UTC()
		job.ScheduledFor = &value
	}
	result, err := tx.Exec("UPDATE execution_queue SET status='running',started_at=?,heartbeat_at=? WHERE id=? AND status='queued'", now.UTC().UnixMilli(), now.UTC().UnixMilli(), job.ID)
	if err != nil {
		return domain.Job{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return domain.Job{}, application.ErrQueueEmpty
	}
	if err = tx.Commit(); err != nil {
		return domain.Job{}, err
	}
	job.Status = "running"
	return job, nil
}

func (r QueueRepository) Complete(id int64, runID, failure string, now time.Time) error {
	_, err := r.DB.Exec(`UPDATE execution_queue SET status='completed',run_id=?,failure_message=?,finished_at=?,heartbeat_at=?
	  WHERE id=? AND status='running'`, nullableString(runID), nullableString(failure), now.UTC().UnixMilli(), now.UTC().UnixMilli(), id)
	return err
}

func (r QueueRepository) AttachRun(id int64, runID string) error {
	result, err := r.DB.Exec(`UPDATE execution_queue SET run_id=? WHERE id=? AND status='running' AND run_id IS NULL`, runID, id)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return errors.New("running queue job unavailable")
	}
	return nil
}

func (r QueueRepository) Heartbeat(id int64, now time.Time) error {
	_, err := r.DB.Exec("UPDATE execution_queue SET heartbeat_at=? WHERE id=? AND status='running'", now.UTC().UnixMilli(), id)
	return err
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func (r QueueRepository) RecoverInterrupted(now time.Time) error {
	_, err := r.DB.Exec(`UPDATE execution_queue SET status='cancelled',finished_at=?,failure_message='服务重启时任务仍在运行，未自动重试以避免重复发送'
      WHERE status='running'`, now.UTC().UnixMilli())
	return err
}

func (r QueueRepository) RealSendingEnabled() (bool, error) {
	var enabled bool
	err := r.DB.QueryRow("SELECT bool_value FROM system_settings WHERE key='real_sending_enabled'").Scan(&enabled)
	return enabled, err
}

func (r QueueRepository) SetRealSendingEnabled(adminID string, enabled bool, now time.Time) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role, status string
	if err = tx.QueryRow("SELECT role,status FROM platform_users WHERE id=?", adminID).Scan(&role, &status); err != nil || role != "admin" || status != "active" {
		return ErrAdminRequired
	}
	if _, err = tx.Exec(`UPDATE system_settings SET bool_value=?,updated_at=?,updated_by=? WHERE key='real_sending_enabled'`,
		enabled, now.UTC().UnixMilli(), adminID); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at)
      VALUES(?,'set_real_sending',json_object('enabled',?),?)`, adminID, enabled, now.UTC().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

func (r QueueRepository) ResetDailyTestUsage(adminID, targetAccount, douyinUID, localDate string, now time.Time) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role, status string
	if err = tx.QueryRow("SELECT role,status FROM platform_users WHERE id=?", adminID).Scan(&role, &status); err != nil || role != "admin" || status != "active" {
		return ErrAdminRequired
	}
	var ownerID string
	if err = tx.QueryRow(`SELECT u.id FROM platform_users u JOIN douyin_accounts a ON a.owner_user_id=u.id
      WHERE u.account=? AND a.uid=?`, targetAccount, douyinUID).Scan(&ownerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return application.ErrAccountNotFound
		}
		return err
	}
	if _, err = tx.Exec(`DELETE FROM daily_test_usage WHERE owner_user_id=? AND douyin_uid=? AND local_date=?`, ownerID, douyinUID, localDate); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,douyin_uid,details_json,created_at)
      VALUES(?,'reset_daily_test_usage',?,?,json_object('local_date',?),?)`, adminID, ownerID, douyinUID, localDate, now.UTC().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}
