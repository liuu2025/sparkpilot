package screenshot

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Store struct {
	DB        *sql.DB
	Root      string
	Retention time.Duration
}

func (s Store) Save(ownerID string, image []byte) (string, error) {
	if ownerID == "" || len(image) == 0 {
		return "", errors.New("empty screenshot")
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw)
	owner := sha256.Sum256([]byte(ownerID))
	dir := filepath.Join(s.Root, hex.EncodeToString(owner[:]))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	ext := ".png"
	if len(image) >= 2 && image[0] == 0xff && image[1] == 0xd8 {
		ext = ".jpg"
	}
	path := filepath.Join(dir, id+ext)
	if err := os.WriteFile(path, image, 0600); err != nil {
		return "", err
	}
	if s.DB != nil {
		now := time.Now().UTC()
		var lifecycle int
		if err := s.DB.QueryRow(`SELECT account_lifecycle_no FROM platform_users WHERE id=?`, ownerID).Scan(&lifecycle); err != nil {
			_ = os.Remove(path)
			return "", err
		}
		var expires any
		if s.Retention > 0 {
			expires = now.Add(s.Retention).UnixMilli()
		}
		relative, err := filepath.Rel(s.Root, path)
		if err != nil {
			_ = os.Remove(path)
			return "", err
		}
		if _, err = s.DB.Exec(`INSERT INTO error_screenshots(id,owner_user_id,owner_lifecycle_no,relative_path,created_at,expires_at)
		  VALUES(?,?,?,?,?,?)`, id, ownerID, lifecycle, filepath.ToSlash(relative), now.UnixMilli(), expires); err != nil {
			_ = os.Remove(path)
			return "", err
		}
	}
	return id, nil
}

func (s Store) Open(ownerID, id string) ([]byte, error) {
	if ownerID == "" || !idPattern.MatchString(id) {
		return nil, os.ErrNotExist
	}
	if s.DB != nil {
		var relative string
		var expires sql.NullInt64
		err := s.DB.QueryRow(`SELECT s.relative_path,s.expires_at FROM error_screenshots s
		  JOIN platform_users current_user ON current_user.id=?
		  WHERE s.id=? AND s.deleted_at IS NULL AND current_user.cancelled_at IS NULL
		    AND s.owner_user_id=current_user.id AND s.owner_lifecycle_no=current_user.account_lifecycle_no AND (
		    (s.owner_user_id=?
		     AND NOT EXISTS(SELECT 1 FROM automation_errors e WHERE e.screenshot_id=s.id)
		     AND NOT EXISTS(SELECT 1 FROM douyin_accounts c WHERE c.credential_screenshot_id=s.id))
		    OR EXISTS(SELECT 1 FROM automation_errors e JOIN automation_runs r ON r.id=e.run_id
		      JOIN douyin_bindings b ON b.id=r.binding_id JOIN douyin_accounts account ON account.uid=r.douyin_uid
		      WHERE e.screenshot_id=s.id AND account.active=1 AND account.owner_user_id=current_user.id
		      AND b.owner_user_id=current_user.id AND b.owner_lifecycle_no=current_user.account_lifecycle_no
		      AND EXISTS(SELECT 1 FROM douyin_bindings active_binding WHERE active_binding.douyin_uid=r.douyin_uid
		        AND active_binding.owner_user_id=current_user.id
		        AND active_binding.owner_lifecycle_no=current_user.account_lifecycle_no AND active_binding.ended_at IS NULL))
		    OR EXISTS(SELECT 1 FROM douyin_accounts a WHERE a.credential_screenshot_id=s.id
		      AND a.owner_user_id=current_user.id AND a.active=1)
		  )`, ownerID, id, ownerID).Scan(&relative, &expires)
		if err != nil || (expires.Valid && expires.Int64 <= time.Now().UTC().UnixMilli()) {
			return nil, os.ErrNotExist
		}
		return os.ReadFile(filepath.Join(s.Root, filepath.FromSlash(relative)))
	}
	owner := sha256.Sum256([]byte(ownerID))
	return os.ReadFile(filepath.Join(s.Root, hex.EncodeToString(owner[:]), id+".png"))
}

func (s Store) OpenAdmin(id string) ([]byte, error) {
	if s.DB == nil || !idPattern.MatchString(id) {
		return nil, os.ErrNotExist
	}
	var relative string
	var expires sql.NullInt64
	if err := s.DB.QueryRow(`SELECT relative_path,expires_at FROM error_screenshots
	  WHERE id=? AND deleted_at IS NULL`, id).Scan(&relative, &expires); err != nil ||
		(expires.Valid && expires.Int64 <= time.Now().UTC().UnixMilli()) {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(s.Root, filepath.FromSlash(relative)))
}

func (s Store) ImportLegacy() error {
	if s.DB == nil {
		return nil
	}
	rows, err := s.DB.Query("SELECT id FROM platform_users")
	if err != nil {
		return err
	}
	var ownerIDs []string
	for rows.Next() {
		var ownerID string
		if err = rows.Scan(&ownerID); err != nil {
			rows.Close()
			return err
		}
		ownerIDs = append(ownerIDs, ownerID)
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, ownerID := range ownerIDs {
		owner := sha256.Sum256([]byte(ownerID))
		dirName := hex.EncodeToString(owner[:])
		entries, readErr := os.ReadDir(filepath.Join(s.Root, dirName))
		if errors.Is(readErr, os.ErrNotExist) {
			continue
		}
		if readErr != nil {
			return readErr
		}
		for _, entry := range entries {
			id := entry.Name()
			if entry.IsDir() || filepath.Ext(id) != ".png" {
				continue
			}
			id = id[:len(id)-len(".png")]
			if !idPattern.MatchString(id) {
				continue
			}
			info, infoErr := entry.Info()
			if infoErr != nil {
				return infoErr
			}
			created := info.ModTime().UTC()
			var expires any
			if s.Retention > 0 {
				expires = created.Add(s.Retention).UnixMilli()
			}
			_, err = s.DB.Exec(`INSERT INTO error_screenshots(id,owner_user_id,owner_lifecycle_no,relative_path,created_at,expires_at)
			  VALUES(?,?,COALESCE((SELECT account_lifecycle_no FROM platform_users WHERE id=?),1),?,?,?)
			  ON CONFLICT(id) DO NOTHING`, id, ownerID, ownerID,
				filepath.ToSlash(filepath.Join(dirName, entry.Name())), created.UnixMilli(), expires)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (s Store) CleanupExpired(now time.Time) error {
	if s.DB == nil {
		return nil
	}
	rows, err := s.DB.Query(`SELECT id,relative_path FROM error_screenshots
      WHERE deleted_at IS NULL AND expires_at IS NOT NULL AND expires_at<=?`, now.UTC().UnixMilli())
	if err != nil {
		return err
	}
	type expiredFile struct{ id, relative string }
	var expired []expiredFile
	for rows.Next() {
		var item expiredFile
		if err = rows.Scan(&item.id, &item.relative); err != nil {
			rows.Close()
			return err
		}
		expired = append(expired, item)
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for _, item := range expired {
		if err = os.Remove(filepath.Join(s.Root, filepath.FromSlash(item.relative))); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if _, err = s.DB.Exec("UPDATE error_screenshots SET deleted_at=? WHERE id=?", now.UTC().UnixMilli(), item.id); err != nil {
			return err
		}
	}
	return nil
}
