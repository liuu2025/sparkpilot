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
	ownerID, douyinUID, message, messageTimeFormat, defaultContentType, defaultEmojiName, timezone, role string
	includeTime                                                                                          bool
	first, second                                                                                        sql.NullInt64
}

func resolveUserTierLimits(q interface{ QueryRow(string, ...any) *sql.Row }, ownerID string, at time.Time) (tierCode string, dailyTargetLimit, dailyScheduledRuns int, err error) {
	var lifecycle int
	if err = q.QueryRow(`SELECT account_lifecycle_no FROM platform_users WHERE id=?`, ownerID).Scan(&lifecycle); err != nil {
		return
	}
	ms := at.UTC().UnixMilli()
	var hasPaid bool
	if err = q.QueryRow(`SELECT EXISTS(
	  SELECT 1 FROM package_entitlements WHERE owner_user_id=? AND starts_at<=? AND expires_at>? AND terminated_at IS NULL
	)`, ownerID, ms, ms).Scan(&hasPaid); err != nil {
		return
	}
	tierCode = "free"
	if hasPaid {
		tierCode = "paid"
	}
	err = q.QueryRow(`SELECT COALESCE(MAX(CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.daily_target_limit ELSE ptc.daily_target_limit END),0),
	  COALESCE(MAX(CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.daily_scheduled_runs ELSE ptc.daily_scheduled_runs END),1)
	  FROM plan_tier_configs ptc
	  LEFT JOIN plan_tier_scheduled_changes s ON s.tier_code=ptc.tier_code
	  WHERE ptc.tier_code='free'
	     OR ptc.tier_code IN (
	       SELECT DISTINCT tier_code FROM package_entitlements
	       WHERE owner_user_id=? AND starts_at<=? AND expires_at>? AND terminated_at IS NULL
	     )`, ms, ms, ownerID, ms, ms).Scan(&dailyTargetLimit, &dailyScheduledRuns)
	if errors.Is(err, sql.ErrNoRows) {
		return tierCode, 0, 1, nil
	}
	return
}

func (r QueueRepository) TierScheduledLimit(ownerID string, at time.Time) (int, error) {
	_, _, runs, err := resolveUserTierLimits(r.DB, ownerID, at)
	return runs, err
}

func hasSelectedSnapshotTargets(db interface {
	QueryRow(string, ...any) *sql.Row
}, ownerID, douyinUID string) (bool, error) {
	var bindingID int64
	err := db.QueryRow(`SELECT id FROM douyin_bindings WHERE owner_user_id=? AND douyin_uid=? AND ended_at IS NULL`, ownerID, douyinUID).Scan(&bindingID)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	var mode string
	err = db.QueryRow(`SELECT target_mode FROM douyin_conversation_snapshots WHERE binding_id=?`, bindingID).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if mode != "selected" {
		return true, nil
	}
	var hasAny bool
	err = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM douyin_snapshot_targets WHERE binding_id=? AND selected=1)`, bindingID).Scan(&hasAny)
	return hasAny, err
}

func (r QueueRepository) EnqueueDueScheduled(now time.Time, grace time.Duration) (int, error) {
	rows, err := r.DB.Query(`SELECT a.owner_user_id,a.uid,s.message_text,s.include_real_time,s.message_time_format,
	  s.default_content_type,s.default_emoji_name,s.timezone,
	  s.schedule_first_minute,s.schedule_second_minute,u.role FROM douyin_accounts a
      JOIN automation_settings s ON s.douyin_uid=a.uid
	  JOIN platform_users u ON u.id=a.owner_user_id
	  WHERE u.status='active' AND a.active=1 AND a.automatic_sending_enabled=1
	    AND a.credential_status NOT IN ('invalid','mismatch','checking')
	    AND ((s.default_content_type='emoji' AND trim(s.default_emoji_name)<>'') OR trim(s.message_text)<>'')
	    AND s.schedule_first_minute IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	var candidates []scheduleCandidate
	for rows.Next() {
		var item scheduleCandidate
		if err = rows.Scan(&item.ownerID, &item.douyinUID, &item.message, &item.includeTime, &item.messageTimeFormat, &item.defaultContentType, &item.defaultEmojiName, &item.timezone, &item.first, &item.second, &item.role); err != nil {
			rows.Close()
			return 0, err
		}
		if item.defaultContentType == "emoji" {
			if strings.TrimSpace(item.defaultEmojiName) == "" {
				continue
			}
		} else if strings.TrimSpace(item.message) == "" {
			continue
		}
		candidates = append(candidates, item)
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	count := 0
	for _, item := range candidates {
		hasTargets, tErr := hasSelectedSnapshotTargets(r.DB, item.ownerID, item.douyinUID)
		if tErr != nil {
			return count, tErr
		}
		if !hasTargets {
			continue
		}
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
				tierCode, dailyLimit, _, tierErr := resolveUserTierLimits(r.DB, item.ownerID, scheduled)
				if tierErr != nil {
					return count, tierErr
				}
				if tierCode == "free" && dailyLimit <= 0 {
					var permBalance int
					if bErr := r.DB.QueryRow(`SELECT COALESCE((SELECT w.balance FROM permanent_quota_wallets w
					  JOIN platform_users u ON u.id=w.owner_user_id AND u.account_lifecycle_no=w.owner_lifecycle_no
					  WHERE w.owner_user_id=?), 0)`, item.ownerID).Scan(&permBalance); bErr != nil {
						return count, bErr
					}
					if permBalance <= 0 {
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
			  default_content_type,default_emoji_name,timezone,occurrence_key,finished_at,failure_message) VALUES(?,?,?,?,?,'cancelled',?,?,?,?,?,?,?,?,?)`,
						item.ownerID, item.douyinUID, "scheduled", scheduled.UTC().UnixMilli(), scheduled.UTC().UnixMilli(),
						item.message, item.includeTime, item.messageTimeFormat, normalizeContentType(item.defaultContentType), item.defaultEmojiName, item.timezone, key, now.UTC().UnixMilli(), "服务停机或调度暂停超过十分钟，计划任务未补发")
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
	  WHERE douyin_uid=? AND source='scheduled' AND status<>'cancelled'
	    AND COALESCE(occurrence_key,'') NOT LIKE '%:retry%'
	    AND scheduled_for>=? AND scheduled_for<?`,
		item.douyinUID, dayStart.UTC().UnixMilli(), dayStart.AddDate(0, 0, 1).UTC().UnixMilli()).Scan(&used); err != nil {
		return false, err
	}
	_, _, runLimit, err := resolveUserTierLimits(tx, item.ownerID, scheduled)
	if err != nil {
		return false, err
	}
	if used >= runLimit {
		msg := "该抖音号今天的定时发送次数已用完，修改发送时间不会增加次数"
		_, err = tx.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,scheduled_for,status,
		  message_text,include_real_time,message_time_format,default_content_type,default_emoji_name,timezone,occurrence_key,finished_at,failure_message)
		  VALUES(?,?,?,?,?,'cancelled',?,?,?,?,?,?,?,?,?)`, item.ownerID, item.douyinUID, "scheduled",
			scheduled.UTC().UnixMilli(), scheduled.UTC().UnixMilli(), item.message, item.includeTime, item.messageTimeFormat,
			normalizeContentType(item.defaultContentType), item.defaultEmojiName, item.timezone,
			key, now.UTC().UnixMilli(), msg)
		if err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	_, err = tx.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,scheduled_for,
	  message_text,include_real_time,message_time_format,default_content_type,default_emoji_name,timezone,occurrence_key) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, item.ownerID,
		item.douyinUID, "scheduled", scheduled.UTC().UnixMilli(), scheduled.UTC().UnixMilli(), item.message,
		item.includeTime, item.messageTimeFormat, normalizeContentType(item.defaultContentType), item.defaultEmojiName, item.timezone, key)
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
	var message, messageTimeFormat, contentType, emojiName, timezone, nickname, credentialStatus string
	var includeTime bool
	err = tx.QueryRow(`SELECT s.message_text,s.include_real_time,s.message_time_format,s.default_content_type,s.default_emoji_name,s.timezone,a.nickname,a.credential_status
      FROM platform_users u JOIN douyin_accounts a ON a.owner_user_id=u.id
      JOIN automation_settings s ON s.douyin_uid=a.uid
	  WHERE u.id=? AND u.status='active' AND a.uid=? AND a.active=1`, ownerID, douyinUID).Scan(&message, &includeTime, &messageTimeFormat, &contentType, &emojiName, &timezone, &nickname, &credentialStatus)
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
	contentType = normalizeContentType(contentType)
	if contentType == "emoji" {
		if strings.TrimSpace(emojiName) == "" {
			return domain.Job{}, application.ErrMessageEmpty
		}
	} else if strings.TrimSpace(message) == "" {
		return domain.Job{}, application.ErrMessageEmpty
	}
	hasTargets, err := hasSelectedSnapshotTargets(tx, ownerID, douyinUID)
	if err != nil {
		return domain.Job{}, err
	}
	if !hasTargets {
		return domain.Job{}, application.ErrNoSelectedTargets
	}
	result, err := tx.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,
		  message_text,include_real_time,message_time_format,default_content_type,default_emoji_name,timezone) VALUES(?,?,?,?,?,?,?,?,?,?)`, ownerID, douyinUID, "test",
		now.UTC().UnixMilli(), message, includeTime, messageTimeFormat, contentType, emojiName, timezone)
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
		Status: "queued", MessageText: message, IncludeRealTime: includeTime, MessageTimeFormat: messageTimeFormat, DefaultContentType: contentType, DefaultEmojiName: emojiName, Timezone: timezone}, nil
}

func (r QueueRepository) DailyOperationUsage(ownerID, douyinUID string, at time.Time) (localDate string, scheduledUsed int, err error) {
	var timezone string
	err = r.DB.QueryRow(`SELECT s.timezone FROM platform_users u
	  JOIN douyin_accounts a ON a.owner_user_id=u.id JOIN automation_settings s ON s.douyin_uid=a.uid
	  WHERE u.id=? AND u.status='active' AND a.uid=? AND a.active=1`, ownerID, douyinUID).Scan(&timezone)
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
	  WHERE douyin_uid=? AND source='scheduled' AND status<>'cancelled'
	    AND COALESCE(occurrence_key,'') NOT LIKE '%:retry%'
	    AND scheduled_for>=? AND scheduled_for<?`,
		douyinUID, dayStart.UTC().UnixMilli(), dayStart.AddDate(0, 0, 1).UTC().UnixMilli()).Scan(&scheduledUsed)
	if err != nil {
		return
	}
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
	if _, err = tx.Exec(`UPDATE execution_queue SET status='cancelled',finished_at=?,heartbeat_at=?,
	  failure_message='自动发送已关闭，延迟重试任务未执行'
	  WHERE status='queued' AND COALESCE(occurrence_key,'') LIKE '%:retry%'
	    AND douyin_uid IN (SELECT uid FROM douyin_accounts WHERE automatic_sending_enabled=0)`,
		now.UTC().UnixMilli(), now.UTC().UnixMilli()); err != nil {
		return domain.Job{}, err
	}
	var job domain.Job
	var ready int64
	var scheduled sql.NullInt64
	nowMS := now.UTC().UnixMilli()
	// Cancel queued scheduled jobs whose owner currently has zero daily quota AND zero permanent quota.
	if _, err = tx.Exec(`UPDATE execution_queue SET status='cancelled',finished_at=?,heartbeat_at=?,
	  failure_message='当前免费额度已关闭且无可用套餐或永久额度，任务未执行'
	  WHERE status='queued' AND source='scheduled' AND owner_user_id IN (
	    SELECT u.id FROM platform_users u
	    WHERE COALESCE((SELECT MAX(CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.daily_target_limit ELSE ptc.daily_target_limit END)
	        FROM plan_tier_configs ptc LEFT JOIN plan_tier_scheduled_changes s ON s.tier_code=ptc.tier_code
	        WHERE ptc.tier_code='free' OR ptc.tier_code IN (
	          SELECT DISTINCT tier_code FROM package_entitlements WHERE owner_user_id=u.id AND starts_at<=? AND expires_at>? AND terminated_at IS NULL
	        )),0)<=0
	      AND COALESCE((SELECT w.balance FROM permanent_quota_wallets w WHERE w.owner_user_id=u.id AND w.owner_lifecycle_no=u.account_lifecycle_no),0)<=0
	  )`, nowMS, nowMS, nowMS, nowMS, nowMS); err != nil {
		return domain.Job{}, err
	}
	err = tx.QueryRow(`SELECT q.id,q.owner_user_id,q.douyin_uid,q.source,q.ready_at,q.scheduled_for,
		  q.message_text,q.include_real_time,q.message_time_format,q.default_content_type,q.default_emoji_name,q.timezone FROM execution_queue q
      JOIN platform_users u ON u.id=q.owner_user_id JOIN douyin_accounts a ON a.uid=q.douyin_uid
	  WHERE q.status='queued' AND q.ready_at<=? AND u.status='active' AND a.active=1
	    AND a.credential_status NOT IN ('invalid','mismatch','checking')
      ORDER BY COALESCE((
        SELECT MAX(CASE WHEN s.effective_at IS NOT NULL AND s.effective_at<=? THEN s.queue_priority ELSE ptc.queue_priority END)
        FROM plan_tier_configs ptc LEFT JOIN plan_tier_scheduled_changes s ON s.tier_code=ptc.tier_code
        WHERE ptc.tier_code='free'
           OR ptc.tier_code IN (
             SELECT DISTINCT tier_code FROM package_entitlements WHERE owner_user_id=u.id AND starts_at<=? AND expires_at>? AND terminated_at IS NULL
           )
      ), 10) DESC,
        q.ready_at,u.created_seq,a.management_order,q.id LIMIT 1`,
		nowMS, nowMS, nowMS, nowMS).Scan(
		&job.ID, &job.OwnerID, &job.DouyinUID, &job.Source, &ready, &scheduled,
		&job.MessageText, &job.IncludeRealTime, &job.MessageTimeFormat, &job.DefaultContentType, &job.DefaultEmojiName, &job.Timezone)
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

func (r QueueRepository) EnqueueScheduledRetry(job domain.Job, runID string, now time.Time, delay time.Duration) (bool, error) {
	if job.Source != "scheduled" || job.ScheduledFor == nil || strings.TrimSpace(runID) == "" || delay <= 0 {
		return false, nil
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var origKey sql.NullString
	if err = tx.QueryRow(`SELECT occurrence_key FROM execution_queue WHERE id=?`, job.ID).Scan(&origKey); err != nil {
		return false, err
	}
	if origKey.Valid && strings.Contains(origKey.String, ":retry") {
		return false, nil
	}

	tz := strings.TrimSpace(job.Timezone)
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	location, err := time.LoadLocation(tz)
	if err != nil {
		return false, err
	}
	scheduledLocal := job.ScheduledFor.In(location)
	retryAt := now.Add(delay)
	retryLocal := retryAt.In(location)
	if retryLocal.Format("2006-01-02") != scheduledLocal.Format("2006-01-02") {
		return false, nil
	}

	var status string
	var verified, unknown int
	if err = tx.QueryRow(`SELECT status,
	  COALESCE(json_extract(payload_json,'$.verified_count'),0),
	  COALESCE(json_extract(payload_json,'$.unknown_count'),0)
	  FROM automation_runs WHERE id=?`, runID).Scan(&status, &verified, &unknown); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if status != "aborted" || verified != 0 || unknown != 0 {
		return false, nil
	}

	var attempted bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM quota_send_attempts WHERE run_id=?)`, runID).Scan(&attempted); err != nil {
		return false, err
	}
	if attempted {
		return false, nil
	}

	var retryableCount, fatalCount int
	if err = tx.QueryRow(`SELECT
	  COALESCE(SUM(CASE WHEN retryable=1 THEN 1 ELSE 0 END),0),
	  COALESCE(SUM(CASE WHEN code IN (
	    'credential_invalid','credential_account_mismatch','account_mismatch',
	    'no_selected_targets','subscription_ended','service_restarted',
	    'security_verification_required'
	  ) THEN 1 ELSE 0 END),0)
	  FROM automation_errors WHERE run_id=?`, runID).Scan(&retryableCount, &fatalCount); err != nil {
		return false, err
	}
	if retryableCount == 0 || fatalCount > 0 {
		return false, nil
	}

	var eligible bool
	if err = tx.QueryRow(`SELECT EXISTS(
	  SELECT 1 FROM douyin_accounts a
	  JOIN platform_users u ON u.id=a.owner_user_id
	  WHERE a.uid=? AND a.owner_user_id=? AND a.active=1 AND a.automatic_sending_enabled=1
	    AND u.status='active' AND u.cancelled_at IS NULL
	    AND a.credential_status NOT IN ('invalid','mismatch','checking')
	)`, job.DouyinUID, job.OwnerID).Scan(&eligible); err != nil {
		return false, err
	}
	if !eligible {
		return false, nil
	}

	dayStart := time.Date(scheduledLocal.Year(), scheduledLocal.Month(), scheduledLocal.Day(), 0, 0, 0, 0, location)
	var retriesUsed int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM execution_queue
	  WHERE douyin_uid=? AND source='scheduled'
	    AND COALESCE(occurrence_key,'') LIKE '%:retry%'
	    AND scheduled_for>=? AND scheduled_for<?`,
		job.DouyinUID, dayStart.UTC().UnixMilli(), dayStart.AddDate(0, 0, 1).UTC().UnixMilli()).Scan(&retriesUsed); err != nil {
		return false, err
	}
	if retriesUsed >= 1 {
		return false, nil
	}

	timeFormat := strings.TrimSpace(job.MessageTimeFormat)
	if timeFormat == "" {
		if job.IncludeRealTime {
			timeFormat = "full"
		} else {
			timeFormat = "none"
		}
	}
	retryKey := fmt.Sprintf("scheduled:%s:%s:job%d:retry1", job.DouyinUID, scheduledLocal.Format("2006-01-02"), job.ID)
	if origKey.Valid && strings.TrimSpace(origKey.String) != "" {
		retryKey = origKey.String + ":retry1"
	}
	res, err := tx.Exec(`INSERT OR IGNORE INTO execution_queue(
	  owner_user_id,douyin_uid,source,ready_at,scheduled_for,
	  message_text,include_real_time,message_time_format,default_content_type,default_emoji_name,timezone,occurrence_key)
	  VALUES(?,?,'scheduled',?,?,?,?,?,?,?,?,?)`,
		job.OwnerID, job.DouyinUID, retryAt.UTC().UnixMilli(), job.ScheduledFor.UTC().UnixMilli(),
		job.MessageText, job.IncludeRealTime, timeFormat, normalizeContentType(job.DefaultContentType), job.DefaultEmojiName, tz, retryKey)
	if err != nil {
		return false, err
	}
	inserted, _ := res.RowsAffected()
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return inserted == 1, nil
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

func normalizeContentType(value string) string {
	if strings.TrimSpace(value) == "emoji" {
		return "emoji"
	}
	return "text"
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
