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
  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.fast_scan'),0)
    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (` + methodSQL + `)='fast_scan') END,
  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.precise_fallback'),0)
    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (` + methodSQL + `)='precise_fallback') END,
  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.direct_open'),0)
    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (` + methodSQL + `)='direct_open') END,
  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.scroll_click_fallback'),0)
    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (` + methodSQL + `)='scroll_click_fallback') END,
  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.not_started'),0)
    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (` + methodSQL + `)='') END`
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
		if err = rows.Scan(&payload, &nickname, &number, &account, &state, &binding, &lifecycle, &counts.Fast, &counts.Fallback, &counts.DirectOpen, &counts.ScrollFallback, &counts.NotStarted); err != nil {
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
  CASE WHEN ` + completedRecoveredSQL + ` THEN 1 ELSE 0 END AS recovered,
  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN 1 ELSE 0 END AS counts_saved` + reportJoins + where + `),
 legacy_methods AS(SELECT
  COALESCE(SUM(CASE WHEN m='fast_scan' THEN 1 ELSE 0 END),0) AS fast_scan,
  COALESCE(SUM(CASE WHEN m='precise_fallback' THEN 1 ELSE 0 END),0) AS precise_fallback,
  COALESCE(SUM(CASE WHEN m='direct_open' THEN 1 ELSE 0 END),0) AS direct_open,
  COALESCE(SUM(CASE WHEN m='scroll_click_fallback' THEN 1 ELSE 0 END),0) AS scroll_click_fallback
  FROM (SELECT (` + methodSQL + `) AS m FROM automation_targets t JOIN filtered f ON f.id=t.run_id WHERE f.counts_saved=0 AND t.status<>'skipped_daily_limit'))
 SELECT COUNT(*),COALESCE(SUM(status='completed'),0),COALESCE(SUM(recovered),0),
 COALESCE(SUM((status='completed_with_errors' AND recovered=0) OR status='aborted'),0),
 COALESCE(SUM(status NOT IN('completed','completed_with_errors','aborted')),0),
 COALESCE(SUM(CASE WHEN COALESCE(json_extract(payload_json,'$.selected_target_count'),0)=0 AND COALESCE(json_extract(payload_json,'$.skipped_daily_limit_count'),0)=0 THEN COALESCE(json_extract(payload_json,'$.snapshot_target_count'),0) ELSE COALESCE(json_extract(payload_json,'$.selected_target_count'),0) END),0),
 COALESCE(SUM(CASE WHEN mode='send' THEN COALESCE(json_extract(payload_json,'$.verified_count'),0) ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN mode='send' THEN COALESCE(json_extract(payload_json,'$.failed_count'),0) ELSE 0 END),0),COALESCE(SUM(json_extract(payload_json,'$.unknown_count')),0),
 COALESCE(SUM(CASE WHEN mode='dry_run' THEN COALESCE(json_extract(payload_json,'$.verified_count'),0) ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN mode='dry_run' THEN COALESCE(json_extract(payload_json,'$.failed_count'),0) ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN counts_saved=1 THEN COALESCE(json_extract(payload_json,'$.method_counts.fast_scan'),0) ELSE 0 END),0) + COALESCE((SELECT fast_scan FROM legacy_methods),0),
 COALESCE(SUM(CASE WHEN counts_saved=1 THEN COALESCE(json_extract(payload_json,'$.method_counts.precise_fallback'),0) ELSE 0 END),0) + COALESCE((SELECT precise_fallback FROM legacy_methods),0),
 COALESCE(SUM(CASE WHEN counts_saved=1 THEN COALESCE(json_extract(payload_json,'$.method_counts.direct_open'),0) ELSE 0 END),0) + COALESCE((SELECT direct_open FROM legacy_methods),0),
 COALESCE(SUM(CASE WHEN counts_saved=1 THEN COALESCE(json_extract(payload_json,'$.method_counts.scroll_click_fallback'),0) ELSE 0 END),0) + COALESCE((SELECT scroll_click_fallback FROM legacy_methods),0)
 FROM filtered`
	err = r.DB.QueryRow(q, args...).Scan(&result.Total, &result.Completed, &result.Recovered, &result.WithErrors, &result.Active, &result.Selected, &result.Success, &result.Failed, &result.Unknown, &result.DryVerified, &result.DryFailed, &result.Fast, &result.Fallback, &result.DirectOpen, &result.ScrollFallback)
	return result, err
}

func (r RunRepository) authorizeRun(viewer string, admin bool, id string) (string, string, string, string, int64, int, error) {
	var nickname, number, account, state string
	var bindingID int64
	var lifecycle int
	var query string
	var args []any
	if admin {
		var allowed bool
		if err := r.DB.QueryRow(`SELECT role='admin' AND status='active' AND cancelled_at IS NULL FROM platform_users WHERE id=?`, viewer).Scan(&allowed); err != nil || !allowed {
			return "", "", "", "", 0, 0, errors.New("administrator role required")
		}
		query = `SELECT a.nickname,a.douyin_id,u.account,
		  CASE WHEN life.ended_at IS NOT NULL THEN 'cancelled' ELSE u.status END,r.binding_id,b.owner_lifecycle_no` +
			reportJoins + ` WHERE r.id=?`
		args = []any{id}
	} else {
		query = `SELECT a.nickname,a.douyin_id,u.account,
		  CASE WHEN life.ended_at IS NOT NULL THEN 'cancelled' ELSE u.status END,r.binding_id,b.owner_lifecycle_no` +
			reportJoins + ` WHERE r.id=? AND u.id=? AND u.cancelled_at IS NULL AND b.owner_lifecycle_no=u.account_lifecycle_no
		  AND a.active=1 AND a.owner_user_id=u.id AND EXISTS(SELECT 1 FROM douyin_bindings current_binding
		  WHERE current_binding.douyin_uid=r.douyin_uid AND current_binding.owner_user_id=u.id
		  AND current_binding.owner_lifecycle_no=u.account_lifecycle_no AND current_binding.ended_at IS NULL)
		  AND r.source<>'dry_run'`
		args = []any{id, viewer}
	}
	err := r.DB.QueryRow(query, args...).Scan(&nickname, &number, &account, &state, &bindingID, &lifecycle)
	return nickname, number, account, state, bindingID, lifecycle, err
}

// GetMetadata loads run overview and method counts without deserializing the
// full targets array from payload_json.
func (r RunRepository) GetMetadata(viewer string, admin bool, id string) (domain.Run, error) {
	nickname, number, account, state, bindingID, lifecycle, err := r.authorizeRun(viewer, admin, id)
	if err != nil {
		return domain.Run{}, err
	}
	var payload []byte
	var counts domain.MethodCounts
	err = r.DB.QueryRow(`SELECT json_remove(r.payload_json,'$.targets'),
	  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.fast_scan'),0)
	    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (`+methodSQL+`)='fast_scan') END,
	  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.precise_fallback'),0)
	    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (`+methodSQL+`)='precise_fallback') END,
	  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.direct_open'),0)
	    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (`+methodSQL+`)='direct_open') END,
	  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.scroll_click_fallback'),0)
	    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (`+methodSQL+`)='scroll_click_fallback') END,
	  CASE WHEN COALESCE(json_extract(r.payload_json,'$.method_counts_saved'),0)=1 THEN COALESCE(json_extract(r.payload_json,'$.method_counts.not_started'),0)
	    ELSE (SELECT COUNT(*) FROM automation_targets t WHERE t.run_id=r.id AND t.status<>'skipped_daily_limit' AND (`+methodSQL+`)='') END
	  FROM automation_runs r WHERE r.id=?`, id).Scan(&payload, &counts.Fast, &counts.Fallback, &counts.DirectOpen, &counts.ScrollFallback, &counts.NotStarted)
	if err != nil {
		return domain.Run{}, err
	}
	var run domain.Run
	if err = json.Unmarshal(payload, &run); err != nil {
		return domain.Run{}, err
	}
	run.AccountNickname, run.AccountDouyinID, run.OwnerAccount, run.OwnerState = nickname, number, account, state
	run.BindingID, run.OwnerLifecycleNo, run.MethodCounts = bindingID, lifecycle, counts
	run.Targets = []domain.Target{}
	return run, nil
}

// QueryTargets paginates directly against the automation_targets table via SQL
// LIMIT/OFFSET instead of loading the entire run payload into memory.
func (r RunRepository) QueryTargets(viewer string, admin bool, id, group string, limit, offset int) (domain.TargetPage, error) {
	if _, _, _, _, _, _, err := r.authorizeRun(viewer, admin, id); err != nil {
		return domain.TargetPage{}, err
	}
	condition := " WHERE run_id=?"
	args := []any{id}
	switch group {
	case "success":
		condition += " AND status IN ('sent','dry_run_verified')"
	case "unknown":
		condition += " AND status='send_unknown'"
	case "skipped":
		condition += " AND status='skipped_daily_limit'"
	case "pending":
		condition += " AND status IN ('pending','locating','opened','retry_pending','sending')"
	case "failed":
		condition += " AND status NOT IN ('sent','dry_run_verified','send_unknown','skipped_daily_limit','pending','locating','opened','retry_pending','sending')"
	}
	page := domain.TargetPage{Targets: []domain.Target{}, Limit: limit, Offset: offset}
	if err := r.DB.QueryRow(`SELECT COUNT(*) FROM automation_targets`+condition, args...).Scan(&page.Total); err != nil {
		return page, err
	}
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.DB.Query(`SELECT payload_json FROM automation_targets`+condition+` ORDER BY rowid ASC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var payload []byte
		var target domain.Target
		if err = rows.Scan(&payload); err != nil {
			return page, err
		}
		if err = json.Unmarshal(payload, &target); err != nil {
			return page, err
		}
		page.Targets = append(page.Targets, target)
	}
	return page, rows.Err()
}
