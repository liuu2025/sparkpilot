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

func requireAdmin(db *sql.DB, id string) error {
	var allowed bool
	if err := db.QueryRow("SELECT role='admin' AND status='active' FROM platform_users WHERE id=?", id).Scan(&allowed); err != nil || !allowed {
		return ErrAdminRequired
	}
	return nil
}

func (r QueueRepository) GetJob(ownerID string, id int64) (domain.Job, error) {
	row := r.DB.QueryRow(jobSelectSQL+` WHERE q.id=? AND q.owner_user_id=? AND a.owner_user_id=? AND a.active=1 AND `+currentLifecycleJobSQL, id, ownerID, ownerID)
	job, err := scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Job{}, application.ErrRunNotFound
	}
	return job, err
}

func (r QueueRepository) GetAllJob(adminID string, id int64) (domain.Job, error) {
	if err := requireAdmin(r.DB, adminID); err != nil {
		return domain.Job{}, err
	}
	job, err := scanJob(r.DB.QueryRow(jobSelectSQL+` WHERE q.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Job{}, application.ErrRunNotFound
	}
	return job, err
}

const jobSelectSQL = `SELECT q.id,q.owner_user_id,u.account,q.douyin_uid,a.nickname,q.source,q.ready_at,
  q.scheduled_for,q.status,q.run_id,
  COALESCE(NULLIF(q.failure_message,''),CASE WHEN ar.status='aborted' THEN '关联发送运行已中止' END),
  q.created_at,q.started_at,q.finished_at,q.heartbeat_at,
  CASE WHEN q.status='queued' THEN (SELECT COUNT(*)+1 FROM execution_queue q2
    JOIN platform_users u2 ON u2.id=q2.owner_user_id
    JOIN douyin_accounts a2 ON a2.uid=q2.douyin_uid
    WHERE q2.status='queued' AND (
      q2.ready_at<q.ready_at OR
      (q2.ready_at=q.ready_at AND u2.created_seq<u.created_seq) OR
      (q2.ready_at=q.ready_at AND u2.created_seq=u.created_seq AND a2.management_order<a.management_order) OR
      (q2.ready_at=q.ready_at AND u2.created_seq=u.created_seq AND a2.management_order=a.management_order AND q2.id<q.id)
    )) END AS queue_position,
  COALESCE(ar.status,''),COALESCE(json_extract(ar.payload_json,'$.current_phase'),'')
  FROM execution_queue q
  JOIN platform_users u ON u.id=q.owner_user_id
  JOIN douyin_accounts a ON a.uid=q.douyin_uid
  LEFT JOIN automation_runs ar ON ar.id=q.run_id`

type rowScanner interface{ Scan(...any) error }

func scanJob(row rowScanner) (domain.Job, error) {
	var job domain.Job
	var readyAt, createdAt int64
	var scheduledAt, startedAt, finishedAt, heartbeatAt, queuePosition sql.NullInt64
	var runID, failure sql.NullString
	err := row.Scan(&job.ID, &job.OwnerID, &job.OwnerAccount, &job.DouyinUID, &job.AccountNickname, &job.Source,
		&readyAt, &scheduledAt, &job.Status, &runID, &failure, &createdAt, &startedAt, &finishedAt, &heartbeatAt, &queuePosition,
		&job.RunStatus, &job.RunPhase)
	if err != nil {
		return domain.Job{}, err
	}
	job.ReadyAt = time.UnixMilli(readyAt).UTC()
	job.CreatedAt = time.UnixMilli(createdAt).UTC()
	job.ScheduledFor = nullableTime(scheduledAt)
	job.StartedAt = nullableTime(startedAt)
	job.FinishedAt = nullableTime(finishedAt)
	job.HeartbeatAt = nullableTime(heartbeatAt)
	job.RunID = runID.String
	job.Failure = failure.String
	if queuePosition.Valid {
		position := int(queuePosition.Int64)
		job.QueuePosition = &position
	}
	return job, nil
}

func nullableTime(value sql.NullInt64) *time.Time {
	if !value.Valid {
		return nil
	}
	parsed := time.UnixMilli(value.Int64).UTC()
	return &parsed
}

func (r QueueRepository) ListJobs(ownerID string, filter domain.JobFilter) (domain.JobPage, error) {
	conditions := []string{"q.owner_user_id=?", "a.owner_user_id=?", "a.active=1", currentLifecycleJobSQL}
	arguments := []any{ownerID, ownerID}
	appendJobFilters(&conditions, &arguments, filter)
	return r.listJobsWhere(conditions, arguments, filter)
}

func (r QueueRepository) ListAllJobs(adminID string, filter domain.JobFilter) (domain.JobPage, error) {
	if err := requireAdmin(r.DB, adminID); err != nil {
		return domain.JobPage{}, err
	}
	conditions := []string{"1=1"}
	arguments := []any{}
	appendJobFilters(&conditions, &arguments, filter)
	return r.listJobsWhere(conditions, arguments, filter)
}

func appendJobFilters(conditions *[]string, arguments *[]any, filter domain.JobFilter) {
	if filter.OwnerAccount != "" {
		*conditions = append(*conditions, "u.account=?")
		*arguments = append(*arguments, filter.OwnerAccount)
	}
	if filter.DouyinUID != "" {
		*conditions = append(*conditions, "q.douyin_uid=?")
		*arguments = append(*arguments, filter.DouyinUID)
	}
	if filter.Status != "" {
		*conditions = append(*conditions, "q.status=?")
		*arguments = append(*arguments, filter.Status)
	}
	if filter.Source != "" {
		*conditions = append(*conditions, "q.source=?")
		*arguments = append(*arguments, filter.Source)
	}
	if filter.CreatedFrom != nil {
		*conditions = append(*conditions, "q.created_at>=?")
		*arguments = append(*arguments, filter.CreatedFrom.UTC().UnixMilli())
	}
	if filter.CreatedTo != nil {
		*conditions = append(*conditions, "q.created_at<?")
		*arguments = append(*arguments, filter.CreatedTo.UTC().UnixMilli())
	}
}

func (r QueueRepository) listJobsWhere(conditions []string, arguments []any, filter domain.JobFilter) (domain.JobPage, error) {
	where := " WHERE " + strings.Join(conditions, " AND ")
	var total int
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM execution_queue q JOIN platform_users u ON u.id=q.owner_user_id JOIN douyin_accounts a ON a.uid=q.douyin_uid`+where, arguments...).Scan(&total); err != nil {
		return domain.JobPage{}, err
	}
	queryArguments := append(append([]any{}, arguments...), filter.Limit, filter.Offset)
	rows, err := r.DB.Query(jobSelectSQL+where+` ORDER BY q.created_at DESC,q.id DESC LIMIT ? OFFSET ?`, queryArguments...)
	if err != nil {
		return domain.JobPage{}, err
	}
	defer rows.Close()
	jobs := make([]domain.Job, 0)
	for rows.Next() {
		job, scanErr := scanJob(rows)
		if scanErr != nil {
			return domain.JobPage{}, scanErr
		}
		jobs = append(jobs, job)
	}
	return domain.JobPage{Jobs: jobs, Total: total}, rows.Err()
}

func (r QueueRepository) ListScheduleConfigs(ownerID string) ([]domain.ScheduleConfig, error) {
	rows, err := r.DB.Query(`SELECT a.uid,a.nickname,a.automatic_sending_enabled,s.timezone,
      s.schedule_first_minute,s.schedule_second_minute
      FROM douyin_accounts a JOIN automation_settings s ON s.douyin_uid=a.uid
	  JOIN platform_users u ON u.id=a.owner_user_id
	  WHERE a.owner_user_id=? AND u.status='active' AND a.active=1 AND s.schedule_first_minute IS NOT NULL
      ORDER BY a.management_order`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	configs := make([]domain.ScheduleConfig, 0)
	for rows.Next() {
		var config domain.ScheduleConfig
		var first, second sql.NullInt64
		if err = rows.Scan(&config.DouyinUID, &config.AccountNickname, &config.AutomaticSendingEnabled,
			&config.Timezone, &first, &second); err != nil {
			return nil, err
		}
		for _, minute := range []sql.NullInt64{first, second} {
			if minute.Valid {
				config.ScheduleTimes = append(config.ScheduleTimes, fmt.Sprintf("%02d:%02d", minute.Int64/60, minute.Int64%60))
			}
		}
		configs = append(configs, config)
	}
	return configs, rows.Err()
}
