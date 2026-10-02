package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
)

type Repository struct{ DataDir, SharedDir string }

func (r Repository) Save(ctx context.Context, identity domain.Identity, state []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// One record commits identity and credentials together. UID never becomes a raw path.
	key := sha256.Sum256([]byte(identity.UID))
	path := filepath.Join(r.DataDir, "accounts", hex.EncodeToString(key[:])+".json")
	owner := domain.Owner(ctx)
	automaticSendingEnabled := false
	if previous, err := os.ReadFile(path); err == nil {
		var stored struct {
			OwnerID                 string `json:"owner_id"`
			AutomaticSendingEnabled bool   `json:"automatic_sending_enabled"`
		}
		if err = json.Unmarshal(previous, &stored); err != nil {
			return err
		}
		if stored.OwnerID == owner {
			automaticSendingEnabled = stored.AutomaticSendingEnabled
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	record := struct {
		OwnerID                 string          `json:"owner_id"`
		Identity                domain.Identity `json:"identity"`
		AutomaticSendingEnabled bool            `json:"automatic_sending_enabled"`
		State                   json.RawMessage `json:"storage_state"`
	}{owner, identity, automaticSendingEnabled, state}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err = atomicWrite(path, data); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(r.SharedDir, "storage-state.json"), state)
}

type storedAccount struct {
	OwnerID                 string          `json:"owner_id"`
	Identity                domain.Identity `json:"identity"`
	AutomaticSendingEnabled bool            `json:"automatic_sending_enabled"`
	State                   json.RawMessage `json:"storage_state"`
}

func (r Repository) List(ownerID string) ([]domain.Account, error) {
	entries, err := os.ReadDir(filepath.Join(r.DataDir, "accounts"))
	if errors.Is(err, os.ErrNotExist) {
		return []domain.Account{}, nil
	}
	if err != nil {
		return nil, err
	}
	accounts := make([]domain.Account, 0)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(r.DataDir, "accounts", entry.Name()))
		if readErr != nil {
			return nil, readErr
		}
		var stored storedAccount
		if err = json.Unmarshal(data, &stored); err != nil {
			return nil, err
		}
		if stored.OwnerID == ownerID {
			accounts = append(accounts, domain.Account{Identity: stored.Identity, AutomaticSendingEnabled: stored.AutomaticSendingEnabled})
		}
	}
	sort.Slice(accounts, func(i, j int) bool { return accounts[i].Identity.Nickname < accounts[j].Identity.Nickname })
	return accounts, nil
}

func (r Repository) SetAutomaticSending(ownerID, uid string, enabled bool) (domain.Account, error) {
	key := sha256.Sum256([]byte(uid))
	path := filepath.Join(r.DataDir, "accounts", hex.EncodeToString(key[:])+".json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return domain.Account{}, application.ErrAccountNotFound
	}
	if err != nil {
		return domain.Account{}, err
	}
	var stored storedAccount
	if err = json.Unmarshal(data, &stored); err != nil {
		return domain.Account{}, err
	}
	if stored.OwnerID != ownerID || stored.Identity.UID != uid {
		return domain.Account{}, application.ErrAccountNotFound
	}
	stored.AutomaticSendingEnabled = enabled
	updated, err := json.Marshal(stored)
	if err != nil {
		return domain.Account{}, err
	}
	if err = atomicWrite(path, updated); err != nil {
		return domain.Account{}, err
	}
	return domain.Account{Identity: stored.Identity, AutomaticSendingEnabled: enabled}, nil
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
