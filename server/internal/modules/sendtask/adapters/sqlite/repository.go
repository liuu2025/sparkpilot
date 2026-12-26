package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sparkpilot/server/internal/modules/sendtask/domain"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"strings"
	"time"
)

type RunRepository struct {
	DB        *sql.DB
	LegacyDir string
}

func (r RunRepository) Save(run domain.Run) error {
	if run.BindingID == 0 {
		_ = r.DB.QueryRow(`SELECT id FROM douyin_bindings
		  WHERE douyin_uid=? AND owner_user_id=? AND ended_at IS NULL`, run.DouyinUID, run.OwnerID).
			Scan(&run.BindingID)
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// A settled result is immutable. Late worker events must not reopen it.
	var settled bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM quota_settlements WHERE run_id=?)`, run.ID).Scan(&settled); err != nil {
		return err
	}
	if settled {
		return nil
	}
	if run.Status == domain.RunCompleted || run.Status == domain.RunCompletedWithErrors || run.Status == domain.RunAborted {
		if err = reconcileSendJournal(tx, &run); err != nil {
			return err
		}
	}
	run.MethodCounts = domain.CountMethods(run.Targets)
	run.MethodCountsSaved = true
	slim := run
	slim.Targets = nil
	payload, err := json.Marshal(slim)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,started_at,finished_at,payload_json,created_at,binding_id)
	  VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET status=excluded.status,
      started_at=excluded.started_at, finished_at=excluded.finished_at, payload_json=excluded.payload_json`,
		run.ID, run.OwnerID, run.DouyinUID, run.Mode, runSource(run), run.Status,
		nullTime(run.StartedAt), nullTime(run.FinishedAt), payload, run.CreatedAt.UnixMilli(), nullableInt64(run.BindingID))
	if err != nil {
		return err
	}
	desiredErrors := len(run.Errors)
	for _, target := range run.Targets {
		desiredErrors += len(target.Errors)
		targetPayload, marshalErr := json.Marshal(target)
		if marshalErr != nil {
			return marshalErr
		}
		_, err = tx.Exec(`INSERT INTO automation_targets(run_id,conversation_id,status,conversation_type,snapshot_index,locate_attempts,send_attempts,updated_at,payload_json)
          VALUES(?,?,?,?,?,?,?,?,?)
          ON CONFLICT(run_id,conversation_id) DO UPDATE SET
            status=excluded.status,
            conversation_type=excluded.conversation_type,
            snapshot_index=excluded.snapshot_index,
            locate_attempts=excluded.locate_attempts,
            send_attempts=excluded.send_attempts,
            updated_at=excluded.updated_at,
            payload_json=excluded.payload_json`,
			run.ID, target.ConversationID, target.Status, target.ConversationType,
			target.SnapshotIndex, target.LocateAttempts, target.SendAttempts, target.UpdatedAt.UnixMilli(), targetPayload)
		if err != nil {
			return err
		}
	}
	var existingErrors int
	if err = tx.QueryRow("SELECT COUNT(*) FROM automation_errors WHERE run_id=?", run.ID).Scan(&existingErrors); err != nil {
		return err
	}
	if desiredErrors != existingErrors {
		if _, err = tx.Exec("DELETE FROM automation_errors WHERE run_id=?", run.ID); err != nil {
			return err
		}
		for _, target := range run.Targets {
			for _, item := range target.Errors {
				if err = insertError(tx, run.ID, target.ConversationID, item); err != nil {
					return err
				}
			}
		}
		for _, item := range run.Errors {
			if err = insertError(tx, run.ID, "", item); err != nil {
				return err
			}
		}
	}
	if err = subscriptionsqlite.SettleRunQuotaTx(tx, run.ID, time.Now()); err != nil {
		return err
	}
	return tx.Commit()
}

func (r RunRepository) Get(ownerID, id string) (domain.Run, error) {
	var payload []byte
	var nickname string
	var bindingID int64
	var lifecycle int
	err := r.DB.QueryRow(`SELECT r.payload_json,a.nickname,r.binding_id,b.owner_lifecycle_no
	  FROM automation_runs r JOIN douyin_bindings b ON b.id=r.binding_id
	  JOIN douyin_accounts a ON a.uid=r.douyin_uid
	  JOIN platform_users u ON u.id=? AND u.cancelled_at IS NULL
	  WHERE r.id=? AND a.active=1 AND a.owner_user_id=u.id
	    AND b.owner_user_id=u.id AND b.owner_lifecycle_no=u.account_lifecycle_no
	    AND EXISTS(SELECT 1 FROM douyin_bindings current_binding
	      WHERE current_binding.douyin_uid=r.douyin_uid AND current_binding.owner_user_id=u.id
	        AND current_binding.owner_lifecycle_no=u.account_lifecycle_no AND current_binding.ended_at IS NULL)`,
		ownerID, id).Scan(&payload, &nickname, &bindingID, &lifecycle)
	if err != nil {
		return domain.Run{}, err
	}
	var run domain.Run
	err = json.Unmarshal(payload, &run)
	run.AccountNickname, run.BindingID, run.OwnerLifecycleNo = nickname, bindingID, lifecycle
	if err == nil && len(run.Targets) == 0 {
		run.Targets, err = loadRunTargets(r.DB, run.ID)
	}
	if err == nil {
		err = r.runDisplay(&run)
	}
	return run, err
}

func (r RunRepository) List(ownerID, douyinUID string, limit, offset int) ([]domain.Run, int, error) {
	where := `a.active=1 AND a.owner_user_id=u.id AND b.owner_user_id=u.id
	  AND b.owner_lifecycle_no=u.account_lifecycle_no AND u.cancelled_at IS NULL
	  AND EXISTS(SELECT 1 FROM douyin_bindings current_binding WHERE current_binding.douyin_uid=r.douyin_uid
	    AND current_binding.owner_user_id=u.id AND current_binding.owner_lifecycle_no=u.account_lifecycle_no
	    AND current_binding.ended_at IS NULL)`
	arguments := []any{ownerID}
	if douyinUID != "" {
		where += " AND r.douyin_uid=?"
		arguments = append(arguments, douyinUID)
	}
	joins := ` FROM automation_runs r JOIN douyin_bindings b ON b.id=r.binding_id
	  JOIN douyin_accounts a ON a.uid=r.douyin_uid JOIN platform_users u ON u.id=?`
	var total int
	if err := r.DB.QueryRow(`SELECT COUNT(*)`+joins+` WHERE `+where, arguments...).Scan(&total); err != nil {
		return nil, 0, err
	}
	arguments = append(arguments, limit, offset)
	rows, err := r.DB.Query(`SELECT r.payload_json,a.nickname,r.binding_id,b.owner_lifecycle_no`+joins+` WHERE `+where+`
      ORDER BY r.created_at DESC LIMIT ? OFFSET ?`, arguments...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	result := make([]domain.Run, 0)
	for rows.Next() {
		var payload []byte
		var nickname string
		var run domain.Run
		var bindingID int64
		var lifecycle int
		if err = rows.Scan(&payload, &nickname, &bindingID, &lifecycle); err != nil {
			return nil, 0, err
		}
		if err = json.Unmarshal(payload, &run); err != nil {
			return nil, 0, err
		}
		run.AccountNickname, run.BindingID, run.OwnerLifecycleNo = nickname, bindingID, lifecycle
		result = append(result, run)
	}
	return result, total, rows.Err()
}

func (r RunRepository) ListAll(adminID string, filter domain.RunFilter) (domain.RunPage, error) {
	var allowed bool
	if err := r.DB.QueryRow("SELECT role='admin' AND status='active' AND cancelled_at IS NULL FROM platform_users WHERE id=?", adminID).Scan(&allowed); err != nil || !allowed {
		return domain.RunPage{}, errors.New("administrator role required")
	}
	conditions := []string{"1=1"}
	arguments := []any{}
	if filter.OwnerAccount != "" {
		conditions = append(conditions, "u.account=?")
		arguments = append(arguments, filter.OwnerAccount)
	}
	if filter.DouyinUID != "" {
		conditions = append(conditions, "r.douyin_uid=?")
		arguments = append(arguments, filter.DouyinUID)
	}
	if filter.Status != "" {
		conditions = append(conditions, "r.status=?")
		arguments = append(arguments, filter.Status)
	}
	if filter.Source != "" {
		conditions = append(conditions, "r.source=?")
		arguments = append(arguments, filter.Source)
	}
	if filter.CreatedFrom != nil {
		conditions = append(conditions, "r.created_at>=?")
		arguments = append(arguments, filter.CreatedFrom.UTC().UnixMilli())
	}
	if filter.CreatedTo != nil {
		conditions = append(conditions, "r.created_at<?")
		arguments = append(arguments, filter.CreatedTo.UTC().UnixMilli())
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	joins := ` FROM automation_runs r JOIN douyin_bindings b ON b.id=r.binding_id
	  JOIN platform_users u ON u.id=b.owner_user_id JOIN douyin_accounts a ON a.uid=r.douyin_uid`
	var total int
	if err := r.DB.QueryRow("SELECT COUNT(*)"+joins+where, arguments...).Scan(&total); err != nil {
		return domain.RunPage{}, err
	}
	queryArguments := append(append([]any{}, arguments...), filter.Limit, filter.Offset)
	rows, err := r.DB.Query("SELECT r.payload_json,a.nickname,u.account,r.binding_id,b.owner_lifecycle_no"+joins+where+` ORDER BY r.created_at DESC LIMIT ? OFFSET ?`, queryArguments...)
	if err != nil {
		return domain.RunPage{}, err
	}
	defer rows.Close()
	page := domain.RunPage{Runs: []domain.Run{}, Total: total}
	for rows.Next() {
		var payload []byte
		var run domain.Run
		var accountName, ownerName string
		var bindingID int64
		var lifecycle int
		if err = rows.Scan(&payload, &accountName, &ownerName, &bindingID, &lifecycle); err != nil {
			return domain.RunPage{}, err
		}
		if err = json.Unmarshal(payload, &run); err != nil {
			return domain.RunPage{}, err
		}
		run.AccountNickname, run.OwnerAccount, run.BindingID, run.OwnerLifecycleNo = accountName, ownerName, bindingID, lifecycle
		page.Runs = append(page.Runs, run)
	}
	return page, rows.Err()
}

func (r RunRepository) GetAll(adminID, id string) (domain.Run, error) {
	var allowed bool
	if err := r.DB.QueryRow("SELECT role='admin' AND status='active' AND cancelled_at IS NULL FROM platform_users WHERE id=?", adminID).Scan(&allowed); err != nil || !allowed {
		return domain.Run{}, errors.New("administrator role required")
	}
	var payload []byte
	var nickname, account string
	var bindingID int64
	var lifecycle int
	if err := r.DB.QueryRow(`SELECT r.payload_json,a.nickname,u.account,r.binding_id,b.owner_lifecycle_no FROM automation_runs r
	  JOIN douyin_bindings b ON b.id=r.binding_id JOIN platform_users u ON u.id=b.owner_user_id
	  JOIN douyin_accounts a ON a.uid=r.douyin_uid WHERE r.id=?`, id).
		Scan(&payload, &nickname, &account, &bindingID, &lifecycle); err != nil {
		return domain.Run{}, err
	}
	var run domain.Run
	if err := json.Unmarshal(payload, &run); err != nil {
		return domain.Run{}, err
	}
	run.AccountNickname, run.OwnerAccount, run.BindingID, run.OwnerLifecycleNo = nickname, account, bindingID, lifecycle
	if len(run.Targets) == 0 {
		if targets, err := loadRunTargets(r.DB, run.ID); err != nil {
			return domain.Run{}, err
		} else {
			run.Targets = targets
		}
	}
	if err := r.runDisplay(&run); err != nil {
		return domain.Run{}, err
	}
	return run, nil
}

func (r RunRepository) ResolveAdminOwner(adminID, douyinUID string) (string, error) {
	var ownerID string
	err := r.DB.QueryRow(`SELECT a.owner_user_id FROM douyin_accounts a
	  JOIN platform_users owner ON owner.id=a.owner_user_id AND owner.status='active' AND owner.cancelled_at IS NULL
	  JOIN platform_users admin ON admin.id=? AND admin.role='admin' AND admin.status='active' AND admin.cancelled_at IS NULL
	  WHERE a.uid=? AND a.active=1`, adminID, douyinUID).Scan(&ownerID)
	return ownerID, err
}

func (r RunRepository) AuditAdminRun(adminID, ownerID, douyinUID, runID, action string) error {
	_, err := r.DB.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,douyin_uid,details_json,created_at)
	  VALUES(?,?,?,?,json_object('run_id',?),?)`, adminID, action, ownerID, douyinUID, runID, time.Now().UTC().UnixMilli())
	return err
}

func (r RunRepository) ImportLegacy() error {
	var count int
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM automation_runs").Scan(&count); err != nil || count > 0 {
		return err
	}
	return filepath.WalkDir(r.LegacyDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var run domain.Run
		if err = json.Unmarshal(data, &run); err != nil {
			return err
		}
		return r.Save(run)
	})
}

func loadRunTargets(db *sql.DB, runID string) ([]domain.Target, error) {
	rows, err := db.Query(`SELECT payload_json FROM automation_targets WHERE run_id=? ORDER BY rowid ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	targets := make([]domain.Target, 0)
	for rows.Next() {
		var payload []byte
		var target domain.Target
		if err = rows.Scan(&payload); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(payload, &target); err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	return targets, rows.Err()
}

func insertError(tx *sql.Tx, runID, conversationID string, item domain.ErrorRecord) error {
	details, err := json.Marshal(item.Details)
	if err != nil {
		return err
	}
	screenshotID := ""
	if item.ScreenshotURL != "" {
		screenshotID = filepath.Base(item.ScreenshotURL)
	}
	_, err = tx.Exec(`INSERT INTO automation_errors(run_id,conversation_id,code,phase,message,retryable,occurred_at,screenshot_id,details_json)
      VALUES(?,?,?,?,?,?,?,?,?)`, runID, nullableString(conversationID), item.Code, item.Phase, item.Message,
		item.Retryable, item.OccurredAt.UnixMilli(), nullableString(screenshotID), details)
	return err
}

func nullTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UnixMilli()
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func nullableInt64(value int64) any {
	if value == 0 {
		return nil
	}
	return value
}

func runSource(run domain.Run) string {
	if run.Source != "" {
		return run.Source
	}
	if run.Mode == "dry_run" {
		return "dry_run"
	}
	return "scheduled"
}
