package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"strings"
	"time"
)

var (
	ErrSnapshotBindingNotFound = errors.New("active douyin binding not found")
	ErrSnapshotInvalidKey      = errors.New("snapshot target key not found")
)

type SnapshotRepository struct {
	DB *sql.DB
}

func (r SnapshotRepository) activeBindingID(ownerID, douyinUID string) (int64, error) {
	var bindingID int64
	err := r.DB.QueryRow(`SELECT b.id FROM douyin_bindings b
	  JOIN douyin_accounts a ON a.uid=b.douyin_uid AND a.owner_user_id=b.owner_user_id AND a.active=1
	  JOIN platform_users u ON u.id=b.owner_user_id AND u.cancelled_at IS NULL
	  WHERE b.owner_user_id=? AND b.douyin_uid=? AND b.owner_lifecycle_no=u.account_lifecycle_no AND b.ended_at IS NULL`,
		ownerID, douyinUID).Scan(&bindingID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrSnapshotBindingNotFound
	}
	return bindingID, err
}

func (r SnapshotRepository) GetSnapshot(ownerID, douyinUID string) (domain.ConversationSnapshot, error) {
	bindingID, err := r.activeBindingID(ownerID, douyinUID)
	if err != nil {
		return domain.ConversationSnapshot{}, err
	}
	return r.getByBinding(bindingID, douyinUID)
}

func (r SnapshotRepository) getByBinding(bindingID int64, douyinUID string) (domain.ConversationSnapshot, error) {
	snapshot := domain.ConversationSnapshot{
		BindingID:  bindingID,
		DouyinUID:  douyinUID,
		TargetMode: domain.TargetModePinned,
		SyncStatus: domain.SnapshotSyncIdle,
		Items:      []domain.SnapshotItem{},
	}
	var syncComplete int
	var syncStartedAt, syncedAt, updatedAt sql.NullInt64
	err := r.DB.QueryRow(`SELECT target_mode,sync_status,sync_error,total_conv_count,sorted_count,
	  direct_count,group_count,pinned_count,sync_complete,sync_elapsed_ms,sync_started_at,synced_at,updated_at
	  FROM douyin_conversation_snapshots WHERE binding_id=?`, bindingID).Scan(
		&snapshot.TargetMode, &snapshot.SyncStatus, &snapshot.SyncError,
		&snapshot.TotalConvCount, &snapshot.SortedCount, &snapshot.DirectCount, &snapshot.GroupCount,
		&snapshot.PinnedCount, &syncComplete, &snapshot.SyncElapsedMS, &syncStartedAt, &syncedAt, &updatedAt,
	)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return domain.ConversationSnapshot{}, err
	}
	if err == nil {
		snapshot.SyncComplete = syncComplete == 1
		snapshot.SyncStartedAt = nullMillisTime(syncStartedAt)
		snapshot.SyncedAt = nullMillisTime(syncedAt)
		snapshot.UpdatedAt = nullMillisTime(updatedAt)
	}
	rows, err := r.DB.Query(`SELECT item_key,conversation_id,short_id,conversation_type,display_name,
	  member_count,pinned,last_sorted_index,present_in_last_sync,selected,
	  content_mode,message_text,message_time_format,emoji_name,updated_at
	  FROM douyin_snapshot_targets WHERE binding_id=?
	  ORDER BY present_in_last_sync DESC, selected DESC,
	    CASE WHEN last_sorted_index < 0 THEN 1 ELSE 0 END ASC,
	    last_sorted_index ASC, display_name ASC, item_key ASC`, bindingID)
	if err != nil {
		return domain.ConversationSnapshot{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item domain.SnapshotItem
		var memberCount sql.NullInt64
		var pinned, present, selected int
		var itemUpdatedAt int64
		if err = rows.Scan(&item.ItemKey, &item.ConversationID, &item.ShortID, &item.ConversationType,
			&item.DisplayName, &memberCount, &pinned, &item.LastSortedIndex, &present, &selected,
			&item.ContentMode, &item.MessageText, &item.MessageTimeFormat, &item.EmojiName, &itemUpdatedAt); err != nil {
			return domain.ConversationSnapshot{}, err
		}
		if item.ContentMode == "" {
			item.ContentMode = domain.ContentModeDefault
		}
		if item.MessageTimeFormat == "" {
			item.MessageTimeFormat = "none"
		}
		if memberCount.Valid {
			v := int(memberCount.Int64)
			item.MemberCount = &v
		}
		item.Pinned = pinned == 1
		item.PresentInLastSync = present == 1
		item.Selected = selected == 1
		item.UpdatedAt = time.UnixMilli(itemUpdatedAt).UTC()
		if item.Selected {
			snapshot.SelectedCount++
		}
		snapshot.Items = append(snapshot.Items, item)
	}
	return snapshot, rows.Err()
}

func (r SnapshotRepository) MarkSyncStarted(ownerID, douyinUID string, at time.Time) (int64, error) {
	bindingID, err := r.activeBindingID(ownerID, douyinUID)
	if err != nil {
		return 0, err
	}
	ms := at.UTC().UnixMilli()
	_, err = r.DB.Exec(`INSERT INTO douyin_conversation_snapshots(binding_id,douyin_uid,target_mode,sync_status,sync_error,sync_started_at,updated_at)
	  VALUES(?,?,'pinned','syncing','',?,?)
	  ON CONFLICT(binding_id) DO UPDATE SET sync_status='syncing', sync_error='', sync_started_at=excluded.sync_started_at, updated_at=excluded.updated_at`,
		bindingID, douyinUID, ms, ms)
	return bindingID, err
}

func (r SnapshotRepository) MarkSyncFailed(bindingID int64, message string, at time.Time) error {
	ms := at.UTC().UnixMilli()
	_, err := r.DB.Exec(`UPDATE douyin_conversation_snapshots SET sync_status='failed', sync_error=?, updated_at=? WHERE binding_id=?`,
		strings.TrimSpace(message), ms, bindingID)
	return err
}

func (r SnapshotRepository) SaveSyncResult(bindingID int64, douyinUID string, result domain.SyncResult, at time.Time) (domain.ConversationSnapshot, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.ConversationSnapshot{}, err
	}
	defer tx.Rollback()
	ms := at.UTC().UnixMilli()
	completeInt := 0
	if result.SyncComplete {
		completeInt = 1
	}
	if _, err = tx.Exec(`INSERT INTO douyin_conversation_snapshots(
	    binding_id,douyin_uid,target_mode,sync_status,sync_error,
	    total_conv_count,sorted_count,direct_count,group_count,pinned_count,
	    sync_complete,sync_elapsed_ms,synced_at,updated_at
	  ) VALUES(?,?,'pinned','succeeded','',?,?,?,?,?,?,?,?,?)
	  ON CONFLICT(binding_id) DO UPDATE SET
	    sync_status='succeeded', sync_error='',
	    total_conv_count=excluded.total_conv_count,
	    sorted_count=excluded.sorted_count,
	    direct_count=excluded.direct_count,
	    group_count=excluded.group_count,
	    pinned_count=excluded.pinned_count,
	    sync_complete=excluded.sync_complete,
	    sync_elapsed_ms=excluded.sync_elapsed_ms,
	    synced_at=excluded.synced_at,
	    updated_at=excluded.updated_at`,
		bindingID, douyinUID,
		result.TotalConvCount, result.SortedCount, result.DirectCount, result.GroupCount, result.PinnedCount,
		completeInt, result.SyncElapsedMS, ms, ms); err != nil {
		return domain.ConversationSnapshot{}, err
	}
	// Mark existing targets absent first; re-synced items flip back to 1 while preserving selected.
	if _, err = tx.Exec(`UPDATE douyin_snapshot_targets SET present_in_last_sync=0, last_sorted_index=-1, updated_at=? WHERE binding_id=?`, ms, bindingID); err != nil {
		return domain.ConversationSnapshot{}, err
	}
	for _, item := range result.Items {
		if item.ConversationID == "" || (item.ConversationType != 1 && item.ConversationType != 2) {
			continue
		}
		key := domain.DeriveSnapshotItemKey(bindingID, item.ConversationID)
		var memberCount any
		if item.MemberCount != nil {
			memberCount = *item.MemberCount
		}
		pinnedInt := 0
		if item.Pinned {
			pinnedInt = 1
		}
		if _, err = tx.Exec(`INSERT INTO douyin_snapshot_targets(
		    binding_id,item_key,conversation_id,short_id,conversation_type,display_name,
		    member_count,pinned,last_sorted_index,present_in_last_sync,selected,updated_at
		  ) VALUES(?,?,?,?,?,?,?,?,?,1,0,?)
		  ON CONFLICT(binding_id,conversation_id) DO UPDATE SET
		    item_key=excluded.item_key,
		    short_id=CASE WHEN excluded.short_id<>'' THEN excluded.short_id ELSE douyin_snapshot_targets.short_id END,
		    conversation_type=excluded.conversation_type,
		    display_name=CASE WHEN excluded.display_name<>'' THEN excluded.display_name ELSE douyin_snapshot_targets.display_name END,
		    member_count=COALESCE(excluded.member_count, douyin_snapshot_targets.member_count),
		    pinned=excluded.pinned,
		    last_sorted_index=excluded.last_sorted_index,
		    present_in_last_sync=1,
		    updated_at=excluded.updated_at`,
			bindingID, key, item.ConversationID, item.ShortID, item.ConversationType,
			strings.TrimSpace(item.DisplayName), memberCount, pinnedInt, item.SortedIndex, ms); err != nil {
			return domain.ConversationSnapshot{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return domain.ConversationSnapshot{}, err
	}
	return r.getByBinding(bindingID, douyinUID)
}

func (r SnapshotRepository) UpdateSelection(ownerID, douyinUID, targetMode string, selectedKeys []string, at time.Time) (domain.ConversationSnapshot, error) {
	if targetMode != domain.TargetModePinned && targetMode != domain.TargetModeSelected {
		return domain.ConversationSnapshot{}, errors.New("invalid target mode")
	}
	bindingID, err := r.activeBindingID(ownerID, douyinUID)
	if err != nil {
		return domain.ConversationSnapshot{}, err
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.ConversationSnapshot{}, err
	}
	defer tx.Rollback()
	ms := at.UTC().UnixMilli()
	if _, err = tx.Exec(`INSERT INTO douyin_conversation_snapshots(binding_id,douyin_uid,target_mode,sync_status,updated_at)
	  VALUES(?,?,?,'idle',?)
	  ON CONFLICT(binding_id) DO UPDATE SET target_mode=excluded.target_mode, updated_at=excluded.updated_at`,
		bindingID, douyinUID, targetMode, ms); err != nil {
		return domain.ConversationSnapshot{}, err
	}
	// Deduplicate and verify every submitted key belongs to this binding.
	seen := make(map[string]struct{}, len(selectedKeys))
	unique := make([]string, 0, len(selectedKeys))
	for _, raw := range selectedKeys {
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, key)
	}
	if len(unique) > 0 {
		for _, key := range unique {
			var exists bool
			if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM douyin_snapshot_targets WHERE binding_id=? AND item_key=?)`, bindingID, key).Scan(&exists); err != nil {
				return domain.ConversationSnapshot{}, err
			}
			if !exists {
				return domain.ConversationSnapshot{}, ErrSnapshotInvalidKey
			}
		}
	}
	if _, err = tx.Exec(`UPDATE douyin_snapshot_targets SET selected=0, updated_at=? WHERE binding_id=?`, ms, bindingID); err != nil {
		return domain.ConversationSnapshot{}, err
	}
	for _, key := range unique {
		if _, err = tx.Exec(`UPDATE douyin_snapshot_targets SET selected=1, updated_at=? WHERE binding_id=? AND item_key=?`, ms, bindingID, key); err != nil {
			return domain.ConversationSnapshot{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return domain.ConversationSnapshot{}, err
	}
	return r.getByBinding(bindingID, douyinUID)
}

func (r SnapshotRepository) UpdateTargetContents(ownerID, douyinUID string, updates []domain.SnapshotTargetContentItem, at time.Time) (domain.ConversationSnapshot, error) {
	bindingID, err := r.activeBindingID(ownerID, douyinUID)
	if err != nil {
		return domain.ConversationSnapshot{}, err
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.ConversationSnapshot{}, err
	}
	defer tx.Rollback()
	ms := at.UTC().UnixMilli()
	for _, item := range updates {
		key := strings.TrimSpace(item.ItemKey)
		if key == "" {
			return domain.ConversationSnapshot{}, ErrSnapshotInvalidKey
		}
		var exists bool
		if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM douyin_snapshot_targets WHERE binding_id=? AND item_key=?)`, bindingID, key).Scan(&exists); err != nil {
			return domain.ConversationSnapshot{}, err
		}
		if !exists {
			return domain.ConversationSnapshot{}, ErrSnapshotInvalidKey
		}
		mode := item.ContentMode
		if mode == "" {
			mode = domain.ContentModeDefault
		}
		tf := item.MessageTimeFormat
		if tf == "" {
			tf = "none"
		}
		msgText := item.MessageText
		emojiName := strings.TrimSpace(item.EmojiName)
		switch mode {
		case domain.ContentModeDefault:
			msgText = ""
			tf = "none"
			emojiName = ""
		case domain.ContentModeText:
			emojiName = ""
		case domain.ContentModeEmoji:
			msgText = ""
			tf = "none"
		default:
			return domain.ConversationSnapshot{}, errors.New("invalid content mode")
		}
		if _, err = tx.Exec(`UPDATE douyin_snapshot_targets
		  SET content_mode=?, message_text=?, message_time_format=?, emoji_name=?, updated_at=?
		  WHERE binding_id=? AND item_key=?`,
			mode, msgText, tf, emojiName, ms, bindingID, key); err != nil {
			return domain.ConversationSnapshot{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return domain.ConversationSnapshot{}, err
	}
	return r.getByBinding(bindingID, douyinUID)
}

func (r SnapshotRepository) ExecutionTargetConfig(ownerID, douyinUID string) (string, []domain.ExecutionTarget, error) {
	bindingID, err := r.activeBindingID(ownerID, douyinUID)
	if err != nil {
		return domain.TargetModePinned, nil, err
	}
	var mode string
	err = r.DB.QueryRow(`SELECT target_mode FROM douyin_conversation_snapshots WHERE binding_id=?`, bindingID).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TargetModePinned, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	if mode != domain.TargetModeSelected {
		return domain.TargetModePinned, nil, nil
	}
	rows, err := r.DB.Query(`SELECT conversation_id,short_id,conversation_type,display_name,
	  content_mode,message_text,message_time_format,emoji_name
	  FROM douyin_snapshot_targets WHERE binding_id=? AND selected=1
	  ORDER BY CASE WHEN last_sorted_index < 0 THEN 1 ELSE 0 END ASC, last_sorted_index ASC, display_name ASC, item_key ASC`, bindingID)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	targets := make([]domain.ExecutionTarget, 0)
	for rows.Next() {
		var t domain.ExecutionTarget
		if err = rows.Scan(&t.ConversationID, &t.ShortID, &t.ConversationType, &t.DisplayName,
			&t.ContentMode, &t.MessageText, &t.MessageTimeFormat, &t.EmojiName); err != nil {
			return "", nil, err
		}
		if t.ContentMode == "" {
			t.ContentMode = domain.ContentModeDefault
		}
		targets = append(targets, t)
	}
	return domain.TargetModeSelected, targets, rows.Err()
}

func (r SnapshotRepository) UpdateDisplayName(bindingID int64, conversationID, displayName string, at time.Time) error {
	name := strings.TrimSpace(displayName)
	if bindingID <= 0 || conversationID == "" || name == "" {
		return nil
	}
	_, err := r.DB.Exec(`UPDATE douyin_snapshot_targets
	  SET display_name=?, updated_at=?
	  WHERE binding_id=? AND conversation_id=? AND display_name<>?`,
		name, at.UTC().UnixMilli(), bindingID, conversationID, name)
	return err
}

func (r SnapshotRepository) RecoverInterruptedSyncs(at time.Time) error {
	ms := at.UTC().UnixMilli()
	_, err := r.DB.Exec(`UPDATE douyin_conversation_snapshots SET sync_status='failed', sync_error='服务重启，快照同步已中断，请重新同步', updated_at=?
	  WHERE sync_status='syncing'`, ms)
	return err
}

func (r SnapshotRepository) ResolveAdminOwner(adminID, douyinUID string) (string, error) {
	var ownerID string
	err := r.DB.QueryRow(`SELECT a.owner_user_id FROM douyin_accounts a
	  JOIN platform_users owner ON owner.id=a.owner_user_id AND owner.status='active' AND owner.cancelled_at IS NULL
	  JOIN platform_users admin ON admin.id=? AND admin.role='admin' AND admin.status='active' AND admin.cancelled_at IS NULL
	  WHERE a.uid=? AND a.active=1`, adminID, douyinUID).Scan(&ownerID)
	return ownerID, err
}

func (r SnapshotRepository) AuditAdminAction(adminID, ownerID, douyinUID, action string) error {
	_, err := r.DB.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,douyin_uid,details_json,created_at)
	  VALUES(?,?,?,?,json_object('source','snapshot_sync'),?)`, adminID, action, ownerID, douyinUID, time.Now().UTC().UnixMilli())
	return err
}

func nullMillisTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.UnixMilli(v.Int64).UTC()
	return &t
}
