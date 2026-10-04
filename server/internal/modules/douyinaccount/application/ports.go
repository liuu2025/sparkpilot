package application

import (
	"context"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"time"
)

type Browser interface {
	Open(context.Context) error
	Observe(context.Context) (domain.Observation, error)
	Act(context.Context, domain.Action) error
	Export(context.Context) ([]byte, error)
	Close()
}

type LoginRuntime struct {
	Display   string
	RemoteURL string
	TempDir   string
	Release   func()
}

type RuntimePool interface {
	Acquire(context.Context, string) (LoginRuntime, error)
}

type ScreenshotBrowser interface {
	Screenshot(context.Context) ([]byte, error)
}

type Repository interface {
	Save(context.Context, domain.Identity, []byte) error
}

type LoginAttemptRepository interface {
	CreateLoginAttempt(domain.Snapshot) error
	UpdateLoginAttempt(domain.Snapshot) error
	RecoverLoginAttempts(time.Time) error
	ListLoginAttempts(string, domain.LoginAttemptFilter) (domain.LoginAttemptPage, error)
}

type AccountRepository interface {
	List(ownerID string) ([]domain.Account, error)
	Capacity(ownerID string) (*int, error)
	Remove(ownerID, uid string) error
	SetAutomaticSending(ownerID, uid string, enabled bool) (domain.Account, error)
	GetAutomationSettings(ownerID, uid string) (domain.AutomationSettings, error)
	SaveAutomationSettings(ownerID string, settings domain.AutomationSettings) (domain.AutomationSettings, error)
}

type AdminAccountRepository interface {
	ListAll(adminID string, filter domain.AccountFilter) (domain.AccountPage, error)
}

type AdminBindingRepository interface {
	ListBindings(adminID string, filter domain.BindingFilter) (domain.BindingPage, error)
}

type CredentialRepository interface {
	StorageState(ownerID, douyinUID string) ([]byte, error)
	CredentialStatus(ownerID, douyinUID string) (string, error)
	AccountActive(ownerID, douyinUID string) (bool, error)
	MarkCredentialChecking(ownerID, douyinUID string, checkedAt time.Time) error
	SaveCredentialResult(ownerID, douyinUID string, result automationdomain.CredentialResult) error
}

type ScreenshotStore interface {
	Save(ownerID string, image []byte) (string, error)
}

type BrowserFactory func(LoginRuntime) Browser
