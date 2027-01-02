package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sparkpilot/server/internal/modules/emoji/domain"
	"strings"
	"time"
)

var ErrNotFound = errors.New("official emoji not found")

type Repository struct {
	DB *sql.DB
}

func (r Repository) ListPublic() ([]domain.Emoji, error) {
	rows, err := r.DB.Query(`SELECT id,name,image_path,source_url,enabled,available,duplicate,sort_order,synced_at,updated_at
	  FROM official_emojis
	  WHERE enabled=1 AND available=1
	  ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanEmojis(rows)
}

func (r Repository) ListAdmin() ([]domain.Emoji, error) {
	rows, err := r.DB.Query(`SELECT id,name,image_path,source_url,enabled,available,duplicate,sort_order,synced_at,updated_at
	  FROM official_emojis
	  ORDER BY available DESC, enabled DESC, sort_order ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanEmojis(rows)
}

func (r Repository) GetByID(id int64) (domain.Emoji, error) {
	row := r.DB.QueryRow(`SELECT id,name,image_path,source_url,enabled,available,duplicate,sort_order,synced_at,updated_at
	  FROM official_emojis WHERE id=?`, id)
	item, err := scanEmoji(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Emoji{}, ErrNotFound
	}
	return item, err
}

func (r Repository) CheckUsable(name string) (bool, string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false, domain.ReasonNotFound, nil
	}
	var enabled, available int
	err := r.DB.QueryRow(`SELECT enabled,available FROM official_emojis WHERE name=?`, trimmed).Scan(&enabled, &available)
	if errors.Is(err, sql.ErrNoRows) {
		return false, domain.ReasonNotFound, nil
	}
	if err != nil {
		return false, "", err
	}
	if enabled != 1 {
		return false, domain.ReasonDisabled, nil
	}
	if available != 1 {
		return false, domain.ReasonUnavailable, nil
	}
	return true, "", nil
}

func (r Repository) ExistingImagePaths() (map[string]string, error) {
	rows, err := r.DB.Query(`SELECT name, image_path FROM official_emojis WHERE image_path<>''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var name, path string
		if err = rows.Scan(&name, &path); err != nil {
			return nil, err
		}
		out[name] = path
	}
	return out, rows.Err()
}

func (r Repository) SaveSync(items []domain.SyncedEmoji, syncedAt time.Time) (int, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	ms := syncedAt.UTC().UnixMilli()
	if _, err = tx.Exec(`UPDATE official_emojis SET available=0, updated_at=?`, ms); err != nil {
		return 0, err
	}
	count := 0
	for _, item := range items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		dupInt := 0
		if item.Duplicate {
			dupInt = 1
		}
		if _, err = tx.Exec(`INSERT INTO official_emojis(
		    name,image_path,source_url,enabled,available,duplicate,sort_order,synced_at,updated_at
		  ) VALUES(?,?,?,1,1,?,?,?,?)
		  ON CONFLICT(name) DO UPDATE SET
		    image_path=CASE WHEN excluded.image_path<>'' THEN excluded.image_path ELSE official_emojis.image_path END,
		    source_url=CASE WHEN excluded.source_url<>'' THEN excluded.source_url ELSE official_emojis.source_url END,
		    available=1,
		    duplicate=excluded.duplicate,
		    sort_order=excluded.sort_order,
		    synced_at=excluded.synced_at,
		    updated_at=excluded.updated_at`,
			name, item.ImagePath, item.SourceURL, dupInt, item.SortOrder, ms, ms); err != nil {
			return 0, err
		}
		count++
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

func (r Repository) Update(id int64, input domain.UpdateEmojiInput, adminID string, at time.Time) (domain.Emoji, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return domain.Emoji{}, err
	}
	defer tx.Rollback()
	var name string
	var curEnabled, curSort int
	if err = tx.QueryRow(`SELECT name,enabled,sort_order FROM official_emojis WHERE id=?`, id).Scan(&name, &curEnabled, &curSort); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Emoji{}, ErrNotFound
		}
		return domain.Emoji{}, err
	}
	newEnabled := curEnabled
	if input.Enabled != nil {
		if *input.Enabled {
			newEnabled = 1
		} else {
			newEnabled = 0
		}
	}
	newSort := curSort
	if input.SortOrder != nil {
		newSort = *input.SortOrder
	}
	ms := at.UTC().UnixMilli()
	if _, err = tx.Exec(`UPDATE official_emojis SET enabled=?, sort_order=?, updated_at=? WHERE id=?`,
		newEnabled, newSort, ms, id); err != nil {
		return domain.Emoji{}, err
	}
	details, _ := json.Marshal(map[string]any{
		"emoji_id":   id,
		"emoji_name": name,
		"enabled":    newEnabled == 1,
		"sort_order": newSort,
	})
	if _, err = tx.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at)
	  VALUES(?,?,?,?)`, adminID, "update_official_emoji", string(details), ms); err != nil {
		return domain.Emoji{}, err
	}
	if err = tx.Commit(); err != nil {
		return domain.Emoji{}, err
	}
	return r.GetByID(id)
}

func (r Repository) LastSyncedAt() (*time.Time, error) {
	var maxMS sql.NullInt64
	if err := r.DB.QueryRow(`SELECT MAX(synced_at) FROM official_emojis WHERE synced_at > 0`).Scan(&maxMS); err != nil {
		return nil, err
	}
	if !maxMS.Valid || maxMS.Int64 <= 0 {
		return nil, nil
	}
	t := time.UnixMilli(maxMS.Int64).UTC()
	return &t, nil
}

func (r Repository) ListSyncAccounts() ([]domain.SyncAccountOption, error) {
	rows, err := r.DB.Query(`SELECT a.uid, a.nickname, u.account
	  FROM douyin_accounts a
	  JOIN platform_users u ON u.id=a.owner_user_id AND u.status='active' AND u.cancelled_at IS NULL
	  WHERE a.active=1 AND a.credential_status NOT IN ('invalid','mismatch','checking')
	  ORDER BY CASE WHEN u.role='admin' THEN 0 ELSE 1 END, u.created_seq, a.management_order`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SyncAccountOption, 0)
	for rows.Next() {
		var opt domain.SyncAccountOption
		if err = rows.Scan(&opt.DouyinUID, &opt.Nickname, &opt.OwnerAccount); err != nil {
			return nil, err
		}
		out = append(out, opt)
	}
	return out, rows.Err()
}

func (r Repository) ResolveSyncAccount(douyinUID string) (ownerID, uid string, err error) {
	if strings.TrimSpace(douyinUID) != "" {
		err = r.DB.QueryRow(`SELECT a.owner_user_id, a.uid
		  FROM douyin_accounts a
		  JOIN platform_users u ON u.id=a.owner_user_id AND u.status='active' AND u.cancelled_at IS NULL
		  WHERE a.uid=? AND a.active=1 AND a.credential_status NOT IN ('invalid','mismatch','checking')`,
			strings.TrimSpace(douyinUID)).Scan(&ownerID, &uid)
		return ownerID, uid, err
	}
	err = r.DB.QueryRow(`SELECT a.owner_user_id, a.uid
	  FROM douyin_accounts a
	  JOIN platform_users u ON u.id=a.owner_user_id AND u.status='active' AND u.cancelled_at IS NULL
	  WHERE a.active=1 AND a.credential_status NOT IN ('invalid','mismatch','checking')
	  ORDER BY CASE WHEN u.role='admin' THEN 0 ELSE 1 END, u.created_seq, a.management_order
	  LIMIT 1`).Scan(&ownerID, &uid)
	return ownerID, uid, err
}

func (r Repository) AuditSync(adminID, ownerID, douyinUID string, syncedCount int, errMsg string) error {
	details, _ := json.Marshal(map[string]any{
		"count":  syncedCount,
		"source": "admin_official_emoji_sync",
		"error":  errMsg,
	})
	_, err := r.DB.Exec(`INSERT INTO admin_audit_log(admin_user_id,action,target_user_id,douyin_uid,details_json,created_at)
	  VALUES(?,?,?,?,?,?)`, adminID, "sync_official_emojis", ownerID, douyinUID, string(details), time.Now().UTC().UnixMilli())
	return err
}

func scanEmojis(rows *sql.Rows) ([]domain.Emoji, error) {
	out := make([]domain.Emoji, 0)
	for rows.Next() {
		item, err := scanEmoji(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

type scanner interface{ Scan(...any) error }

func scanEmoji(s scanner) (domain.Emoji, error) {
	var item domain.Emoji
	var enabled, available, duplicate int
	var syncedAt, updatedAt int64
	if err := s.Scan(&item.ID, &item.Name, &item.ImagePath, &item.SourceURL, &enabled, &available, &duplicate, &item.SortOrder, &syncedAt, &updatedAt); err != nil {
		return domain.Emoji{}, err
	}
	item.Enabled = enabled == 1
	item.Available = available == 1
	item.Duplicate = duplicate == 1
	if item.ImagePath != "" {
		item.ImageURL = fmt.Sprintf("/api/v1/official-emojis/%d/image", item.ID)
	}
	if syncedAt > 0 {
		t := time.UnixMilli(syncedAt).UTC()
		item.SyncedAt = &t
	}
	item.UpdatedAt = time.UnixMilli(updatedAt).UTC()
	return item, nil
}
