package application

import (
	"errors"
	"fmt"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"strings"
	"time"
)

var ErrAccountNotFound = errors.New("douyin account not found")
var ErrInvalidSettings = errors.New("invalid automation settings")
var ErrMessageRequired = errors.New("请填写自定义消息；附带时间不能单独作为发送内容")
var ErrSettingsIncomplete = errors.New("请至少设置一个发送时间")
var ErrAccountLimit = errors.New("普通平台账号最多同时管理两个抖音号")

type AccountService struct{ repository AccountRepository }

func NewAccountService(repository AccountRepository) *AccountService {
	return &AccountService{repository: repository}
}

func (s *AccountService) List(ownerID string) ([]domain.Account, error) {
	return s.repository.List(ownerID)
}

func (s *AccountService) ListAll(adminID string, filter domain.AccountFilter) (domain.AccountPage, error) {
	repository, ok := s.repository.(AdminAccountRepository)
	if !ok {
		return domain.AccountPage{}, errors.New("administrator account query unavailable")
	}
	return repository.ListAll(adminID, filter)
}

func (s *AccountService) ListBindings(adminID string, filter domain.BindingFilter) (domain.BindingPage, error) {
	repository, ok := s.repository.(AdminBindingRepository)
	if !ok {
		return domain.BindingPage{}, errors.New("administrator binding query unavailable")
	}
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return repository.ListBindings(adminID, filter)
}

func (s *AccountService) Capacity(ownerID string) (*int, error) {
	return s.repository.Capacity(ownerID)
}

func (s *AccountService) Remove(ownerID, uid string) error {
	return s.repository.Remove(ownerID, uid)
}

func (s *AccountService) SetAutomaticSending(ownerID, uid string, enabled bool) (domain.Account, error) {
	if enabled {
		settings, err := s.repository.GetAutomationSettings(ownerID, uid)
		if err != nil {
			return domain.Account{}, err
		}
		if strings.TrimSpace(settings.MessageText) == "" {
			return domain.Account{}, ErrMessageRequired
		}
		if len(settings.ScheduleTimes) == 0 {
			return domain.Account{}, ErrSettingsIncomplete
		}
	}
	return s.repository.SetAutomaticSending(ownerID, uid, enabled)
}

func (s *AccountService) GetAutomationSettings(ownerID, uid string) (domain.AutomationSettings, error) {
	return s.repository.GetAutomationSettings(ownerID, uid)
}

func (s *AccountService) SaveAutomationSettings(ownerID, uid, message string, includeRealTime bool, messageTimeFormat string, scheduleTimes []string) (domain.AutomationSettings, error) {
	settings, err := normalizeSettings(uid, message, includeRealTime, messageTimeFormat, scheduleTimes)
	if err != nil {
		return domain.AutomationSettings{}, err
	}
	return s.repository.SaveAutomationSettings(ownerID, settings)
}

func normalizeSettings(uid, message string, includeRealTime bool, messageTimeFormat string, scheduleTimes []string) (domain.AutomationSettings, error) {
	if strings.TrimSpace(message) == "" {
		return domain.AutomationSettings{}, ErrMessageRequired
	}
	if messageTimeFormat == "" {
		if includeRealTime {
			messageTimeFormat = "full"
		} else {
			messageTimeFormat = "none"
		}
	}
	if messageTimeFormat != "none" && messageTimeFormat != "full" && messageTimeFormat != "compact" {
		return domain.AutomationSettings{}, fmt.Errorf("%w: 消息时间格式无效", ErrInvalidSettings)
	}
	if len(scheduleTimes) > 2 {
		return domain.AutomationSettings{}, fmt.Errorf("%w: 最多设置两个发送时间", ErrInvalidSettings)
	}
	minutes := make([]int, 0, len(scheduleTimes))
	normalized := make([]string, 0, len(scheduleTimes))
	seen := map[int]bool{}
	for _, value := range scheduleTimes {
		parsed, err := time.Parse("15:04", value)
		if err != nil || parsed.Format("15:04") != value {
			return domain.AutomationSettings{}, fmt.Errorf("%w: 时间必须为 HH:MM", ErrInvalidSettings)
		}
		minute := parsed.Hour()*60 + parsed.Minute()
		if seen[minute] {
			return domain.AutomationSettings{}, fmt.Errorf("%w: 发送时间不能重复", ErrInvalidSettings)
		}
		seen[minute] = true
		minutes = append(minutes, minute)
		normalized = append(normalized, value)
	}
	if len(minutes) == 2 {
		difference := minutes[0] - minutes[1]
		if difference < 0 {
			difference = -difference
		}
		if difference < 120 || difference > 1320 {
			return domain.AutomationSettings{}, fmt.Errorf("%w: 两个发送时间必须至少间隔两小时", ErrInvalidSettings)
		}
	}
	return domain.AutomationSettings{
		DouyinUID: uid, MessageText: message, IncludeRealTime: messageTimeFormat != "none", MessageTimeFormat: messageTimeFormat,
		ScheduleTimes: normalized, Timezone: "Asia/Shanghai", UpdatedAt: time.Now().UTC(),
	}, nil
}
