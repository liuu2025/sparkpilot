package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sparkpilot/server/internal/modules/identity/domain"
)

type Repository struct{ Path string }

func (r Repository) Load() ([]domain.Credential, error) {
	data, err := os.ReadFile(r.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var users []domain.Credential
	err = json.Unmarshal(data, &users)
	return users, err
}
func (r Repository) Save(users []domain.Credential) error {
	data, err := json.MarshalIndent(users, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(r.Path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(r.Path), ".users-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), r.Path)
}
