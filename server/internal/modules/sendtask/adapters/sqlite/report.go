package sqlite

import (
	"encoding/json"
	"errors"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"strings"
)

const reportJoins = ` FROM automation_runs r
 JOIN douyin_bindings b ON b.id=r.binding_id
 JOIN platform_users u ON u.id=b.owner_user_id
 JOIN platform_account_lifecycles life ON life.user_id=b.owner_user_id AND life.lifecycle_no=b.owner_lifecycle_no
 JOIN douyin_accounts a ON a.uid=r.douyin_uid `

func (r RunRepository) runDisplay(run *domain.Run) error {
	return r.DB.QueryRow(`SELECT a.douyin_id,CASE WHEN life.ended_at IS NOT NULL THEN 'cancelled' ELSE u.status END
	 FROM automation_runs r JOIN douyin_bindings b ON b.id=r.binding_id
	 JOIN douyin_accounts a ON a.uid=r.douyin_uid JOIN platform_users u ON u.id=b.owner_user_id
	 JOIN platform_account_lifecycles life ON life.user_id=u.id AND life.lifecycle_no=b.owner_lifecycle_no
	 WHERE r.id=?`, run.ID).Scan(&run.AccountDouyinID, &run.OwnerState)
}

// Matches domain.FinalMethod including records created before locate_method.
const methodSQL = `CASE WHEN COALESCE(json_extract(t.payload_json,'$.locate_method'),'')<>'' THEN json_extract(t.payload_json,'$.locate_method')
 WHEN t.locate_attempts>1 OR (COALESCE(json_extract(t.payload_json,'$.fast_scan_seen'),0)=0 AND t.locate_attempts>0) THEN 'precise_fallback'
 WHEN json_extract(t.payload_json,'$.fast_scan_seen')=1 THEN 'fast_scan' ELSE '' END`

// completedRecoveredSQL identifies successful runs which only retain an error
// status because the worker had to recover its browser once. It is a report
// status only; persisted run statuses remain backward compatible.
const completedRecoveredSQL = `(r.status='completed_with_errors'
 AND COALESCE(json_extract(r.payload_json,'$.failed_count'),0)=0
 AND COALESCE(json_extract(r.payload_json,'$.unknown_count'),0)=0
 AND COALESCE(json_extract(r.payload_json,'$.pending_count'),0)=0
 AND (COALESCE(json_extract(r.payload_json,'$.global_recovery_attempts'),0)>0
   OR COALESCE(json_extract(r.payload_json,'$.worker_restart_attempts'),0)>0))`

func (r RunRepository) reportWhere(viewer string, admin bool, f domain.RunFilter) (string, []any, error) {
	conditions, args := []string{"1=1"}, []any{}
	if admin {
		var allowed bool
		if err := r.DB.QueryRow(`SELECT role='admin' AND status='active' AND cancelled_at IS NULL FROM platform_users WHERE id=?`, viewer).Scan(&allowed); err != nil || !allowed {
			return "", nil, errors.New("administrator role required")
		}
	} else {
		conditions = append(conditions, `u.id=? AND u.cancelled_at IS NULL AND b.owner_lifecycle_no=u.account_lifecycle_no
   AND a.active=1 AND a.owner_user_id=u.id AND EXISTS(SELECT 1 FROM douyin_bindings current_binding
   WHERE current_binding.douyin_uid=r.douyin_uid AND current_binding.owner_user_id=u.id
   AND current_binding.owner_lifecycle_no=u.account_lifecycle_no AND current_binding.ended_at IS NULL)
   AND r.source<>'dry_run'`)
		args = append(args, viewer)
	}
	if f.OwnerAccount != "" {
		conditions = append(conditions, "u.account=?")
		args = append(args, f.OwnerAccount)
	}
	if f.DouyinUID != "" {
		conditions = append(conditions, "r.douyin_uid=?")
		args = append(args, f.DouyinUID)
	}
	if f.Query != "" {
		conditions = append(conditions, `(r.id LIKE ? ESCAPE '\' OR a.nickname LIKE ? ESCAPE '\' OR a.douyin_id LIKE ? ESCAPE '\' OR
   ('R-'||strftime('%Y%m%d',r.created_at/1000,'unixepoch','+8 hours')||'-'||upper(substr(r.id,1,6))) LIKE ? ESCAPE '\')`)
		query := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(f.Query) + "%"
		args = append(args, query, query, query, query)
	}
	if f.Status == "completed_recovered" {
		conditions = append(conditions, completedRecoveredSQL)
	} else if f.Status == "completed_with_errors" {
		conditions = append(conditions, "r.status='completed_with_errors' AND NOT "+completedRecoveredSQL)
	} else if f.Status != "" {
		conditions = append(conditions, "r.status=?")
		args = append(args, f.Status)
	}
	if f.Source != "" {
		conditions = append(conditions, "r.source=?")
		args = append(args, f.Source)
	}
	if f.CreatedFrom != nil {
		conditions = append(conditions, "r.created_at>=?")
		args = append(args, f.CreatedFrom.UnixMilli())
	}
	if f.CreatedTo != nil {
		conditions = append(conditions, "r.created_at<?")
		args = append(args, f.CreatedTo.UnixMilli())
	}
	if f.Method != "" {
		conditions = append(conditions, `EXISTS(SELECT 1 FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (`+methodSQL+`)=?)`)
		args = append(args, f.Method)
	}
	if f.HasFailures {
		conditions = append(conditions, `(COALESCE(json_extract(r.payload_json,'$.failed_count'),0)>0 OR COALESCE(json_extract(r.payload_json,'$.unknown_count'),0)>0 OR r.status='aborted')`)
	}
	return " WHERE " + strings.Join(conditions, " AND "), args, nil
}

func (r RunRepository) QueryRuns(viewer string, admin bool, f domain.RunFilter) (domain.RunPage, error) {
	where, args, err := r.reportWhere(viewer, admin, f)
	if err != nil {
		return domain.RunPage{}, err
	}
	page := domain.RunPage{Runs: []domain.Run{}}
	if err = r.DB.QueryRow("SELECT COUNT(*)"+reportJoins+where, args...).Scan(&page.Total); err != nil {
		return page, err
	}
	q := `SELECT json_remove(r.payload_json,'$.targets','$.errors'),a.nickname,a.douyin_id,u.account,
  CASE WHEN life.ended_at IS NOT NULL THEN 'cancelled' ELSE u.status END,r.binding_id,b.owner_lifecycle_no,
  (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (` + methodSQL + `)='fast_scan'),
  (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (` + methodSQL + `)='precise_fallback'),
  (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (` + methodSQL + `)='')`
	rows, err := r.DB.Query(q+reportJoins+where+` ORDER BY r.created_at DESC,r.id DESC LIMIT ? OFFSET ?`, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var payload []byte
		var item domain.Run
		var nickname, number, account, state string
		var binding int64
		var lifecycle int
		var counts domain.MethodCounts
		if err = rows.Scan(&payload, &nickname, &number, &account, &state, &binding, &lifecycle, &counts.Fast, &counts.Fallback, &counts.NotStarted); err != nil {
			return page, err
		}
		if err = json.Unmarshal(payload, &item); err != nil {
			return page, err
		}
		item.AccountNickname, item.AccountDouyinID, item.OwnerAccount, item.OwnerState = nickname, number, account, state
		item.BindingID, item.OwnerLifecycleNo, item.MethodCounts = binding, lifecycle, counts
		item.Targets = []domain.Target{}
		page.Runs = append(page.Runs, item)
	}
	return page, rows.Err()
}

func (r RunRepository) SummarizeRuns(viewer string, admin bool, f domain.RunFilter) (domain.RunSummary, error) {
	where, args, err := r.reportWhere(viewer, admin, f)
	if err != nil {
		return domain.RunSummary{}, err
	}
	var result domain.RunSummary
	// One SQLite statement keeps task totals and target totals on the same snapshot.
	q := `WITH filtered AS(SELECT r.id,r.mode,r.status,r.payload_json,
  CASE WHEN ` + completedRecoveredSQL + ` THEN 1 ELSE 0 END AS recovered` + reportJoins + where + `),
 methods AS(SELECT t.status,(` + methodSQL + `) AS method FROM automation_targets t JOIN filtered f ON f.id=t.run_id)
 SELECT COUNT(*),COALESCE(SUM(status='completed'),0),COALESCE(SUM(recovered),0),
 COALESCE(SUM((status='completed_with_errors' AND recovered=0) OR status='aborted'),0),
 COALESCE(SUM(status NOT IN('completed','completed_with_errors','aborted')),0),
 COALESCE(SUM(CASE WHEN COALESCE(json_extract(payload_json,'$.selected_target_count'),0)=0 AND COALESCE(json_extract(payload_json,'$.skipped_daily_limit_count'),0)=0 THEN COALESCE(json_extract(payload_json,'$.snapshot_target_count'),0) ELSE COALESCE(json_extract(payload_json,'$.selected_target_count'),0) END),0),
 COALESCE(SUM(CASE WHEN mode='send' THEN COALESCE(json_extract(payload_json,'$.verified_count'),0) ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN mode='send' THEN COALESCE(json_extract(payload_json,'$.failed_count'),0) ELSE 0 END),0),COALESCE(SUM(json_extract(payload_json,'$.unknown_count')),0),
 COALESCE(SUM(CASE WHEN mode='dry_run' THEN COALESCE(json_extract(payload_json,'$.verified_count'),0) ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN mode='dry_run' THEN COALESCE(json_extract(payload_json,'$.failed_count'),0) ELSE 0 END),0),
 (SELECT COUNT(*) FROM methods WHERE status<>'skipped_daily_limit' AND method='fast_scan'),
 (SELECT COUNT(*) FROM methods WHERE status<>'skipped_daily_limit' AND method='precise_fallback') FROM filtered`
	err = r.DB.QueryRow(q, args...).Scan(&result.Total, &result.Completed, &result.Recovered, &result.WithErrors, &result.Active, &result.Selected, &result.Success, &result.Failed, &result.Unknown, &result.DryVerified, &result.DryFailed, &result.Fast, &result.Fallback)
	return result, err
}
