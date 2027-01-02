package application

import (
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
)

type ManagementRepository interface {
	AdminAccount(adminID, uid string) (domain.AdminAccount, error)
	AdminSettings(adminID, uid string) (domain.AutomationSettings, error)
	AdminSaveSettings(adminID string, settings domain.AutomationSettings) (domain.AutomationSettings, error)
	AdminAutomatic(adminID, uid string, enabled bool) (domain.Account, error)
	AdminOwner(adminID, uid string) (string, error)
	AuditAdminAction(adminID, ownerID, uid, action string) error
}

func (s *AccountService) AdminOwner(adminID, uid string) (string, error) {
	r, err := s.manager()
	if err != nil {
		return "", err
	}
	return r.AdminOwner(adminID, uid)
}

func (s *AccountService) AuditAdminAction(adminID, ownerID, uid, action string) error {
	r, err := s.manager()
	if err != nil {
		return err
	}
	return r.AuditAdminAction(adminID, ownerID, uid, action)
}

func (s *AccountService) manager() (ManagementRepository, error) {
	repo, ok := s.repository.(ManagementRepository)
	if !ok {
		return nil, errors.New("account management unavailable")
	}
	return repo, nil
}
func (s *AccountService) AdminAccount(adminID, uid string) (domain.AdminAccount, error) {
	r, e := s.manager()
	if e != nil {
		return domain.AdminAccount{}, e
	}
	return r.AdminAccount(adminID, uid)
}
func (s *AccountService) AdminSettings(adminID, uid string) (domain.AutomationSettings, error) {
	r, e := s.manager()
	if e != nil {
		return domain.AutomationSettings{}, e
	}
	return r.AdminSettings(adminID, uid)
}
func (s *AccountService) AdminSaveSettings(adminID, uid, message string, include bool, messageTimeFormat, defaultContentType, defaultEmojiName string, times []string) (domain.AutomationSettings, error) {
	settings, err := s.normalizeAndValidateSettings(uid, message, include, messageTimeFormat, defaultContentType, defaultEmojiName, times)
	if err != nil {
		return domain.AutomationSettings{}, err
	}
	repo, err := s.manager()
	if err != nil {
		return domain.AutomationSettings{}, err
	}
	return repo.AdminSaveSettings(adminID, settings)
}
func (s *AccountService) AdminAutomatic(adminID, uid string, enabled bool) (domain.Account, error) {
	r, e := s.manager()
	if e != nil {
		return domain.Account{}, e
	}
	return r.AdminAutomatic(adminID, uid, enabled)
}
