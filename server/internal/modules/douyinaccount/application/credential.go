package application

import (
	"context"
	"errors"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sync"
	"time"
)

var (
	ErrCredentialCheckActive = errors.New("该抖音号的登录凭证正在检测")
	ErrCredentialInvalid     = errors.New("登录已失效，请重新登录抖音号")
	ErrCredentialMismatch    = errors.New("登录账号不匹配，请重新登录正确的抖音号")
)

type CredentialService struct {
	mu          sync.Mutex
	checks      map[string]bool
	factory     automationapp.BrowserFactory
	coordinator *automationapp.Coordinator
	repository  CredentialRepository
	screenshots ScreenshotStore
}

func NewCredentialService(factory automationapp.BrowserFactory, coordinator *automationapp.Coordinator, repository CredentialRepository, screenshots ScreenshotStore) *CredentialService {
	return &CredentialService{checks: make(map[string]bool), factory: factory, coordinator: coordinator, repository: repository, screenshots: screenshots}
}

func (s *CredentialService) Start(ownerID, douyinUID string) (automationdomain.CredentialResult, error) {
	status, err := s.repository.CredentialStatus(ownerID, douyinUID)
	if err != nil {
		return automationdomain.CredentialResult{}, ErrAccountNotFound
	}
	switch status {
	case "invalid":
		return automationdomain.CredentialResult{}, ErrCredentialInvalid
	case "mismatch":
		return automationdomain.CredentialResult{}, ErrCredentialMismatch
	case "checking":
		return automationdomain.CredentialResult{}, ErrCredentialCheckActive
	}
	state, err := s.repository.StorageState(ownerID, douyinUID)
	if err != nil {
		return automationdomain.CredentialResult{}, ErrAccountNotFound
	}
	key := ownerID + "\x00" + douyinUID
	s.mu.Lock()
	if s.checks[key] {
		s.mu.Unlock()
		return automationdomain.CredentialResult{}, ErrCredentialCheckActive
	}
	s.checks[key] = true
	s.mu.Unlock()
	now := time.Now().UTC()
	if err = s.repository.MarkCredentialChecking(ownerID, douyinUID, now); err != nil {
		s.mu.Lock()
		delete(s.checks, key)
		s.mu.Unlock()
		return automationdomain.CredentialResult{}, err
	}
	go s.run(key, ownerID, douyinUID, state)
	return automationdomain.CredentialResult{Status: "checking", CheckedAt: now, Message: "正在检测登录凭证"}, nil
}

func (s *CredentialService) run(key, ownerID, douyinUID string, state []byte) {
	defer func() {
		s.mu.Lock()
		delete(s.checks, key)
		s.mu.Unlock()
	}()
	s.coordinator.Lock()
	defer s.coordinator.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	browser := s.factory()
	defer browser.Close()
	result := automationdomain.CredentialResult{Status: "unknown", CheckedAt: time.Now().UTC(), Message: "暂时无法确认登录凭证状态"}
	if openErr := browser.Open(ctx, state, douyinUID); openErr != nil {
		result.Message = "打开抖音聊天页面失败"
	} else {
		result = automationapp.InspectCredential(ctx, browser, douyinUID)
	}
	if result.Status != "valid" && s.screenshots != nil {
		if image, shotErr := browser.Screenshot(ctx); shotErr == nil {
			if id, saveErr := s.screenshots.Save(ownerID, image); saveErr == nil {
				result.ScreenshotURL = "/api/v1/error-screenshots/" + id
			}
		}
	}
	_ = s.repository.SaveCredentialResult(ownerID, douyinUID, result)
}

func (s *CredentialService) SaveCredentialResult(ownerID, douyinUID string, result automationdomain.CredentialResult) error {
	return s.repository.SaveCredentialResult(ownerID, douyinUID, result)
}

func (s *CredentialService) StorageState(ownerID, douyinUID string) ([]byte, error) {
	return s.repository.StorageState(ownerID, douyinUID)
}

func (s *CredentialService) CredentialStatus(ownerID, douyinUID string) (string, error) {
	return s.repository.CredentialStatus(ownerID, douyinUID)
}

func (s *CredentialService) AccountActive(ownerID, douyinUID string) (bool, error) {
	return s.repository.AccountActive(ownerID, douyinUID)
}
