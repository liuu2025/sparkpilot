package application

import (
	"errors"
	"sparkpilot/server/internal/modules/scheduler/domain"
	"time"
)

var (
	ErrAccountNotFound    = errors.New("douyin account not found")
	ErrRunNotFound        = errors.New("execution job not found")
	ErrSendingDisabled    = errors.New("真实发送功能尚未启用")
	ErrQueueEmpty         = errors.New("execution queue is empty")
	ErrDailyTestLimit     = errors.New("该抖音号今天的两次测试发送机会已用完")
	ErrInvalidDate        = errors.New("日期必须为 YYYY-MM-DD")
	ErrMessageEmpty       = errors.New("请填写自定义消息；附带时间不能单独作为发送内容")
	ErrSubscriptionEnded  = errors.New("套餐尚未生效或已到期")
	ErrCredentialInvalid  = errors.New("登录已失效，请重新登录抖音号")
	ErrCredentialMismatch = errors.New("登录账号不匹配，请重新登录正确的抖音号")
	ErrCredentialChecking = errors.New("正在检测登录状态，请稍后再试")
)

type Executor interface {
	Execute(domain.Job, func(string) error) (string, error)
}

type EntitlementProvider interface {
	HasActive(ownerID string, at time.Time) (bool, error)
}

type TargetUsageProvider interface {
	DailyTargetUsage(ownerID, douyinUID string, at time.Time) (used, limit int, unlimited bool, err error)
}

type AllowanceProvider interface {
	EntitlementProvider
	TargetUsageProvider
}

type QueueRepository interface {
	EnqueueDueScheduled(time.Time, time.Duration) (int, error)
	EnqueueTest(ownerID, douyinUID string, now time.Time) (domain.Job, error)
	ClaimNext(time.Time) (domain.Job, error)
	GetJob(ownerID string, id int64) (domain.Job, error)
	GetAllJob(adminID string, id int64) (domain.Job, error)
	ListJobs(ownerID string, filter domain.JobFilter) (domain.JobPage, error)
	ListAllJobs(adminID string, filter domain.JobFilter) (domain.JobPage, error)
	ListScheduleConfigs(ownerID string) ([]domain.ScheduleConfig, error)
	DailyOperationUsage(ownerID, douyinUID string, at time.Time) (localDate string, scheduledUsed, testUsed int, admin bool, err error)
	Complete(id int64, runID, failure string, now time.Time) error
	AttachRun(id int64, runID string) error
	Heartbeat(id int64, now time.Time) error
	RecoverInterrupted(time.Time) error
	ResetDailyTestUsage(adminID, targetAccount, douyinUID, localDate string, now time.Time) error
	RealSendingEnabled() (bool, error)
	SetRealSendingEnabled(adminID string, enabled bool, now time.Time) error
}
