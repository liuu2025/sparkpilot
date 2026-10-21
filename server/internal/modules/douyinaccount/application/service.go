package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"sync"
	"time"
)

var (
	ErrCapacity = errors.New("当前有其他用户正在添加抖音号，请稍后再试")
	ErrBusy     = errors.New("登录操作正在处理中，请稍后重试")
	ErrNotFound = errors.New("登录任务不存在")
	ErrState    = errors.New("当前登录阶段不能执行该操作")
)

const maxConcurrentLoginSessions = 1

type session struct {
	snapshot     domain.Snapshot
	qr           []byte
	qrObservedAt time.Time
	actions      chan domain.Action
	cancel       context.CancelFunc
	done         chan struct{}
}

type Config struct {
	MaxConcurrent      int
	StartupTimeout     time.Duration
	LoginTimeout       time.Duration
	PollInterval       time.Duration
	PostLoginStableFor time.Duration
}

func (c Config) defaults() Config {
	if c.MaxConcurrent != maxConcurrentLoginSessions {
		c.MaxConcurrent = maxConcurrentLoginSessions
	}
	if c.StartupTimeout <= 0 {
		c.StartupTimeout = time.Minute
	}
	if c.LoginTimeout <= 0 {
		c.LoginTimeout = 5 * time.Minute
	}
	if c.PollInterval <= 0 {
		c.PollInterval = time.Second
	}
	if c.PostLoginStableFor <= 0 {
		c.PostLoginStableFor = 3 * time.Second
	}
	return c
}

type Service struct {
	mu          sync.RWMutex
	sessions    map[string]*session
	factory     BrowserFactory
	runtimes    RuntimePool
	repository  Repository
	attempts    LoginAttemptRepository
	screenshots ScreenshotStore
	config      Config
}

func New(factory BrowserFactory, runtimes RuntimePool, repository Repository, config Config, stores ...ScreenshotStore) *Service {
	var screenshots ScreenshotStore
	if len(stores) > 0 {
		screenshots = stores[0]
	}
	attempts, _ := repository.(LoginAttemptRepository)
	if attempts != nil {
		if err := attempts.RecoverLoginAttempts(time.Now().UTC()); err != nil {
			log.Printf("恢复抖音登录记录失败 err=%v", err)
		}
	}
	return &Service{sessions: make(map[string]*session), factory: factory, runtimes: runtimes, repository: repository, attempts: attempts, screenshots: screenshots, config: config.defaults()}
}

func (s *Service) Start(owners ...string) (domain.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	expected := ""
	if len(owners) > 1 {
		expected = owners[1]
	}
	if expected != "" {
		repo, ok := s.repository.(AccountRepository)
		if !ok {
			return domain.Snapshot{}, ErrAccountNotFound
		}
		accounts, err := repo.List(ownerFrom(owners))
		if err != nil {
			return domain.Snapshot{}, err
		}
		found := false
		for _, account := range accounts {
			if account.Identity.UID == expected {
				found = true
				break
			}
		}
		if !found {
			return domain.Snapshot{}, ErrAccountNotFound
		}
	}
	active := 0
	for id, old := range s.sessions {
		if old.snapshot.Status.Terminal() {
			delete(s.sessions, id)
			continue
		}
		active++
		if old.snapshot.OwnerID == ownerFrom(owners) {
			if old.snapshot.ExpectedUID != expected {
				return domain.Snapshot{}, ErrBusy
			}
			return cloneSnapshot(old.snapshot), nil
		}
	}
	if active >= s.config.MaxConcurrent {
		return domain.Snapshot{}, ErrCapacity
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return domain.Snapshot{}, err
	}
	id := hex.EncodeToString(raw)
	now := time.Now().UTC()
	ctx, cancel := context.WithCancel(context.Background())
	owner := ownerFrom(owners)
	ctx = domain.WithOwner(ctx, owner)
	ctx = domain.WithLoginSession(ctx, id)
	ctx = domain.WithExpectedUID(ctx, expected)
	item := &session{snapshot: domain.Snapshot{OwnerID: owner, ID: id, Status: domain.Starting, CreatedAt: now, UpdatedAt: now}, actions: make(chan domain.Action, 1), cancel: cancel, done: make(chan struct{})}
	item.snapshot.ExpectedUID = expected
	if s.attempts != nil {
		if err := s.attempts.CreateLoginAttempt(item.snapshot); err != nil {
			cancel()
			return domain.Snapshot{}, err
		}
	}
	s.sessions[id] = item
	go s.run(ctx, item)
	return item.snapshot, nil
}

func (s *Service) ListLoginAttempts(adminID string, filter domain.LoginAttemptFilter) (domain.LoginAttemptPage, error) {
	if s.attempts == nil {
		return domain.LoginAttemptPage{}, errors.New("login attempt repository unavailable")
	}
	return s.attempts.ListLoginAttempts(adminID, filter)
}

func ownerFrom(owners []string) string {
	if len(owners) == 0 {
		return ""
	}
	return owners[0]
}

func cloneSnapshot(snapshot domain.Snapshot) domain.Snapshot {
	if snapshot.Identity != nil {
		copy := *snapshot.Identity
		snapshot.Identity = &copy
	}
	if snapshot.Error != nil {
		copy := *snapshot.Error
		snapshot.Error = &copy
	}
	if snapshot.ExpiresAt != nil {
		copy := *snapshot.ExpiresAt
		snapshot.ExpiresAt = &copy
	}
	return snapshot
}

func (s *Service) Get(id string) (domain.Snapshot, []byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.sessions[id]
	if !ok {
		return domain.Snapshot{}, nil, ErrNotFound
	}
	return cloneSnapshot(item.snapshot), append([]byte(nil), item.qr...), nil
}

func (s *Service) Current(owner string) (domain.Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.sessions {
		if item.snapshot.OwnerID == owner && !item.snapshot.Status.Terminal() {
			return cloneSnapshot(item.snapshot), true
		}
	}
	return domain.Snapshot{}, false
}

func (s *Service) Submit(id string, a domain.Action) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.sessions[id]
	if !ok {
		return ErrNotFound
	}
	if item.snapshot.Status.Terminal() {
		return ErrState
	}
	switch a.Kind {
	case "cancel":
		item.cancel()
		return nil
	case "choose_sms":
		if item.snapshot.Status != domain.WaitingVerification {
			return ErrState
		}
	case "submit_sms", "resend_sms":
		if item.snapshot.Status != domain.WaitingSMS {
			return ErrState
		}
	default:
		return ErrState
	}
	select {
	case item.actions <- a:
		return nil
	default:
		return ErrBusy
	}
}

func (s *Service) Close() {
	s.mu.RLock()
	items := make([]*session, 0, len(s.sessions))
	for _, item := range s.sessions {
		items = append(items, item)
		item.cancel()
	}
	s.mu.RUnlock()
	for _, item := range items {
		<-item.done
	}
}
