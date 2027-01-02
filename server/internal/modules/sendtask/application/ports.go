package application

import (
	"errors"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	"sparkpilot/server/internal/modules/sendtask/domain"
	subscriptiondomain "sparkpilot/server/internal/modules/subscription/domain"
	"time"
)

var (
	ErrRunNotFound        = errors.New("send run not found")
	ErrAccountNotFound    = errors.New("douyin account not found")
	ErrRunAlreadyActive   = errors.New("a send run is already active for this account")
	ErrCredentialInvalid  = errors.New("登录已失效，请重新登录抖音号")
	ErrCredentialMismatch = errors.New("登录账号不匹配，请重新登录正确的抖音号")
	ErrCredentialChecking = errors.New("正在检测登录状态，请稍后再试")
)

type Browser = automationapp.Browser
type BrowserFactory = automationapp.BrowserFactory

type CredentialProvider interface {
	StorageState(ownerID, douyinUID string) ([]byte, error)
	CredentialStatus(ownerID, douyinUID string) (string, error)
	AccountActive(ownerID, douyinUID string) (bool, error)
}

type AllowanceProvider interface {
	ReserveDailyTargets(ownerID, douyinUID, runID string, requested int, at time.Time) (subscriptiondomain.Allowance, error)
	BeginTargetSend(runID, conversationID string, at time.Time) error
	FinishTargetSend(runID, conversationID, outcome string, at time.Time) error
}

type RunRepository interface {
	Save(domain.Run) error
	Get(ownerID, id string) (domain.Run, error)
	List(ownerID, douyinUID string, limit, offset int) ([]domain.Run, int, error)
}

type AdminRunRepository interface {
	ListAll(adminID string, filter domain.RunFilter) (domain.RunPage, error)
	GetAll(adminID, id string) (domain.Run, error)
	ResolveAdminOwner(adminID, douyinUID string) (string, error)
	AuditAdminRun(adminID, ownerID, douyinUID, runID, action string) error
}

type CredentialStatusRecorder interface {
	SaveCredentialResult(ownerID, douyinUID string, result automationdomain.CredentialResult) error
}

type ScreenshotStore interface {
	Save(ownerID string, image []byte) (string, error)
}

type EmojiChecker interface {
	CheckUsable(name string) (bool, string, error)
}

// WorkerExecutor runs one browser automation run outside the HTTP process.
// Every progress snapshot is persisted by the parent through publish.
type WorkerExecutor interface {
	Execute(run domain.Run, storageState []byte, request domain.ExecutionRequest, publish func(domain.Run) error) (domain.Run, error)
}
