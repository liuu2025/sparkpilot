package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
)

func (r Repository) ImportLegacy() error {
	var count int
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM douyin_accounts").Scan(&count); err != nil || count > 0 {
		return err
	}
	entries, err := os.ReadDir(r.LegacyDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool {
		left, _ := entries[i].Info()
		right, _ := entries[j].Info()
		if left.ModTime().Equal(right.ModTime()) {
			return entries[i].Name() < entries[j].Name()
		}
		return left.ModTime().Before(right.ModTime())
	})
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(r.LegacyDir, entry.Name()))
		if readErr != nil {
			return readErr
		}
		var record struct {
			OwnerID                 string          `json:"owner_id"`
			Identity                domain.Identity `json:"identity"`
			AutomaticSendingEnabled bool            `json:"automatic_sending_enabled"`
			State                   json.RawMessage `json:"storage_state"`
		}
		if err = json.Unmarshal(data, &record); err != nil {
			return err
		}
		ctx := domain.WithOwner(context.Background(), record.OwnerID)
		if err = r.Save(ctx, record.Identity, record.State); err != nil {
			return err
		}
		if record.AutomaticSendingEnabled {
			if _, err = r.SetAutomaticSending(record.OwnerID, record.Identity.UID, true); err != nil {
				return err
			}
		}
	}
	return nil
}

func atomicWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err = file.Chmod(0600); err != nil {
		file.Close()
		return err
	}
	if _, err = file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
