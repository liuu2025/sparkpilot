package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sparkpilot/server/internal/modules/sendtask/domain"
)

var runIDPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)

type RunRepository struct{ DataDir string }

func (r RunRepository) Save(run domain.Run) error {
	data, err := json.Marshal(run)
	if err != nil {
		return err
	}
	return atomicWrite(r.path(run.OwnerID, run.ID), data)
}

func (r RunRepository) Get(ownerID, id string) (domain.Run, error) {
	if !runIDPattern.MatchString(id) {
		return domain.Run{}, os.ErrNotExist
	}
	data, err := os.ReadFile(r.path(ownerID, id))
	if err != nil {
		return domain.Run{}, err
	}
	var run domain.Run
	if err = json.Unmarshal(data, &run); err != nil {
		return domain.Run{}, err
	}
	if run.OwnerID != ownerID {
		return domain.Run{}, os.ErrNotExist
	}
	return run, nil
}

func (r RunRepository) path(ownerID, id string) string {
	owner := sha256.Sum256([]byte(ownerID))
	return filepath.Join(r.DataDir, "automation", "runs", hex.EncodeToString(owner[:]), id+".json")
}

type CredentialProvider struct{ DataDir string }

func (p CredentialProvider) StorageState(ownerID, douyinUID string) ([]byte, error) {
	key := sha256.Sum256([]byte(douyinUID))
	data, err := os.ReadFile(filepath.Join(p.DataDir, "accounts", hex.EncodeToString(key[:])+".json"))
	if err != nil {
		return nil, err
	}
	var record struct {
		OwnerID  string `json:"owner_id"`
		Identity struct {
			UID string `json:"uid"`
		} `json:"identity"`
		State json.RawMessage `json:"storage_state"`
	}
	if err = json.Unmarshal(data, &record); err != nil {
		return nil, err
	}
	if record.OwnerID != ownerID || record.Identity.UID != douyinUID || len(record.State) == 0 {
		return nil, errors.New("douyin account not found")
	}
	return append([]byte(nil), record.State...), nil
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
