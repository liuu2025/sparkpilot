package application

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/sendtask/domain"
	"strings"
	"sync"
	"time"
)

type Service struct {
	mu               sync.RWMutex
	coordinator      *automationapp.Coordinator
	runs             map[string]domain.Run
	syncing          map[string]bool
	factory          BrowserFactory
	credentials      CredentialProvider
	repository       RunRepository
	snapshots        SnapshotRepository
	screenshots      ScreenshotStore
	credentialStatus CredentialStatusRecorder
	allowances       AllowanceProvider
	emojis           EmojiChecker
	processingLimit  func(int) time.Duration
	worker           WorkerExecutor
}

func (s *Service) SetWorker(worker WorkerExecutor) { s.worker = worker }
func (s *Service) SetEmojis(emojis EmojiChecker)   { s.emojis = emojis }

func New(factory BrowserFactory, coordinator *automationapp.Coordinator, credentials CredentialProvider, repository RunRepository, screenshots ScreenshotStore, credentialStatus CredentialStatusRecorder, allowances AllowanceProvider) *Service {
	return &Service{runs: make(map[string]domain.Run), syncing: make(map[string]bool), factory: factory, coordinator: coordinator, credentials: credentials, repository: repository, screenshots: screenshots, credentialStatus: credentialStatus, allowances: allowances, processingLimit: ordinaryProcessingLimit}
}

func (s *Service) StartDryRun(ownerID, douyinUID string) (domain.Run, error) {
	active, activeErr := s.credentials.AccountActive(ownerID, douyinUID)
	if activeErr != nil || !active {
		return domain.Run{}, ErrAccountNotFound
	}
	if err := s.ensureCredentialRunnable(ownerID, douyinUID); err != nil {
		return domain.Run{}, err
	}
	state, err := s.credentials.StorageState(ownerID, douyinUID)
	if err != nil {
		return domain.Run{}, ErrAccountNotFound
	}
	execRequest := domain.ExecutionRequest{OwnerID: ownerID, DouyinUID: douyinUID}
	if s.snapshots != nil {
		if mode, targets, cfgErr := s.snapshots.ExecutionTargetConfig(ownerID, douyinUID); cfgErr == nil {
			execRequest.TargetMode = mode
			if mode == domain.TargetModeSelected {
				execRequest.SelectedTargets = targets
			}
		}
	}
	if execRequest.TargetMode == domain.TargetModeSelected && len(execRequest.SelectedTargets) == 0 {
		return domain.Run{}, ErrNoSelectedTargets
	}
	s.mu.Lock()
	for _, run := range s.runs {
		if run.DouyinUID == douyinUID && !runFinished(run.Status) {
			s.mu.Unlock()
			return domain.Run{}, ErrRunAlreadyActive
		}
	}
	raw := make([]byte, 20)
	if _, err = rand.Read(raw); err != nil {
		s.mu.Unlock()
		return domain.Run{}, err
	}
	now := time.Now().UTC()
	run := domain.Run{ID: hex.EncodeToString(raw), OwnerID: ownerID, DouyinUID: douyinUID, Mode: "dry_run", Source: "dry_run", Status: domain.RunCreated, CreatedAt: now, Targets: []domain.Target{}}
	s.runs[run.ID] = cloneRun(run)
	s.mu.Unlock()
	if err = s.repository.Save(run); err != nil {
		return domain.Run{}, err
	}
	go s.executeManaged(run, state, execRequest)
	return publicRun(run), nil
}

func (s *Service) StartAdminDryRun(adminID, douyinUID string) (domain.Run, error) {
	repository, ok := s.repository.(AdminRunRepository)
	if !ok {
		return domain.Run{}, errors.New("administrator run actions unavailable")
	}
	ownerID, err := repository.ResolveAdminOwner(adminID, douyinUID)
	if err != nil {
		return domain.Run{}, ErrAccountNotFound
	}
	run, err := s.StartDryRun(ownerID, douyinUID)
	if err != nil {
		return domain.Run{}, err
	}
	if err = repository.AuditAdminRun(adminID, ownerID, douyinUID, run.ID, "admin_start_dry_run"); err != nil {
		return domain.Run{}, err
	}
	return run, nil
}

func (s *Service) Execute(request domain.ExecutionRequest) (domain.Run, error) {
	return s.ExecuteWithStarted(request, nil)
}

func (s *Service) ExecuteWithStarted(request domain.ExecutionRequest, started func(string) error) (domain.Run, error) {
	if err := s.ensureCredentialRunnable(request.OwnerID, request.DouyinUID); err != nil {
		return domain.Run{}, err
	}
	state, err := s.credentials.StorageState(request.OwnerID, request.DouyinUID)
	if err != nil {
		return domain.Run{}, ErrAccountNotFound
	}
	if request.TargetMode == "" && s.snapshots != nil {
		if mode, targets, cfgErr := s.snapshots.ExecutionTargetConfig(request.OwnerID, request.DouyinUID); cfgErr == nil {
			request.TargetMode = mode
			if mode == domain.TargetModeSelected {
				request.SelectedTargets = targets
			}
		}
	}
	if request.TargetMode == domain.TargetModeSelected && len(request.SelectedTargets) == 0 {
		return domain.Run{}, ErrNoSelectedTargets
	}
	raw := make([]byte, 20)
	if _, err = rand.Read(raw); err != nil {
		return domain.Run{}, err
	}
	now := time.Now().UTC()
	run := domain.Run{ID: hex.EncodeToString(raw), OwnerID: request.OwnerID, DouyinUID: request.DouyinUID,
		Mode: "send", Source: request.Source, Status: domain.RunCreated, CreatedAt: now, Targets: []domain.Target{}}
	s.mu.Lock()
	s.runs[run.ID] = cloneRun(run)
	s.mu.Unlock()
	if err = s.repository.Save(run); err != nil {
		return domain.Run{}, err
	}
	if started != nil {
		if err = started(run.ID); err != nil {
			now := time.Now().UTC()
			run.Status, run.FinishedAt = domain.RunAborted, &now
			run.Errors = append(run.Errors, domain.ErrorRecord{Code: "queue_run_attach_failed", Message: "无法把发送运行关联到队列任务", Phase: domain.PhaseInitialization, OccurredAt: now, Details: map[string]any{"reason": err.Error()}})
			s.publish(run)
			return run, err
		}
	}
	s.executeManaged(run, state, request)
	s.mu.RLock()
	result := cloneRun(s.runs[run.ID])
	s.mu.RUnlock()
	return result, nil
}

func (s *Service) ensureCredentialRunnable(ownerID, douyinUID string) error {
	status, err := s.credentials.CredentialStatus(ownerID, douyinUID)
	if err != nil {
		return ErrAccountNotFound
	}
	switch status {
	case "invalid":
		return ErrCredentialInvalid
	case "mismatch":
		return ErrCredentialMismatch
	case "checking":
		return ErrCredentialChecking
	default:
		return nil
	}
}

func (s *Service) executeManaged(run domain.Run, state []byte, request domain.ExecutionRequest) {
	if s.worker == nil {
		s.execute(run, state, request)
		return
	}
	s.coordinator.Lock()
	defer s.coordinator.Unlock()
	result, err := s.worker.Execute(run, state, request, func(progress domain.Run) error {
		return s.acceptWorkerProgress(progress)
	})
	if err != nil && !runFinished(result.Status) {
		now := time.Now().UTC()
		result.Status = domain.RunAborted
		result.FinishedAt = &now
		result.Errors = append(result.Errors, domain.ErrorRecord{
			Code: "automation_worker_failed", Message: err.Error(), Phase: result.CurrentPhase,
			Retryable: false, OccurredAt: now,
		})
	}
	s.publish(result)
}

func (s *Service) acceptWorkerProgress(run domain.Run) error {
	copy := cloneRun(run)
	if err := s.repository.Save(copy); err != nil {
		return err
	}
	s.mu.Lock()
	s.runs[run.ID] = copy
	s.mu.Unlock()
	return nil
}

// RunPrepared is the isolated worker entry point. The caller already obtained
// the credential state and created the authoritative run record.
func (s *Service) RunPrepared(run domain.Run, state []byte, request domain.ExecutionRequest) domain.Run {
	s.execute(run, state, request)
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneRun(s.runs[run.ID])
}

func (s *Service) Get(ownerID, id string) (domain.Run, error) {
	run, err := s.repository.Get(ownerID, id)
	if err != nil {
		return domain.Run{}, ErrRunNotFound
	}
	active, err := s.credentials.AccountActive(ownerID, run.DouyinUID)
	if err != nil || !active {
		return domain.Run{}, ErrRunNotFound
	}
	return publicRun(run), nil
}

func (s *Service) List(ownerID, douyinUID string, limit, offset int) ([]domain.Run, int, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	runs, total, err := s.repository.List(ownerID, douyinUID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	for index := range runs {
		runs[index] = publicRun(runs[index])
	}
	return runs, total, nil
}

func (s *Service) ListAll(adminID string, filter domain.RunFilter) (domain.RunPage, error) {
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	repository, ok := s.repository.(AdminRunRepository)
	if !ok {
		return domain.RunPage{}, errors.New("administrator run query unavailable")
	}
	page, err := repository.ListAll(adminID, filter)
	if err != nil {
		return domain.RunPage{}, err
	}
	for index := range page.Runs {
		page.Runs[index] = publicAdminRun(page.Runs[index])
		page.Runs[index].Targets = []domain.Target{}
		page.Runs[index].Errors = nil
	}
	return page, nil
}

func (s *Service) GetAll(adminID, id string) (domain.Run, error) {
	repository, ok := s.repository.(AdminRunRepository)
	if !ok {
		return domain.Run{}, ErrRunNotFound
	}
	run, err := repository.GetAll(adminID, id)
	if err != nil {
		return domain.Run{}, ErrRunNotFound
	}
	return publicAdminRun(run), nil
}

func (s *Service) publish(run domain.Run) {
	copy := cloneRun(run)
	s.mu.Lock()
	s.runs[run.ID] = copy
	s.mu.Unlock()
	err := s.repository.Save(copy)
	if runFinished(copy.Status) {
		for attempt := 0; err != nil && attempt < 2; attempt++ {
			time.Sleep(50 * time.Millisecond)
			err = s.repository.Save(copy)
		}
	}
	if err != nil {
		log.Printf("persist send run %s (%s): %v; interrupted runs will be recovered at startup", copy.ID, copy.Status, err)
	}
}

func cloneRun(run domain.Run) domain.Run {
	data, _ := json.Marshal(run)
	var result domain.Run
	_ = json.Unmarshal(data, &result)
	return result
}

func publicRun(run domain.Run) domain.Run {
	copy := publicAdminRun(run)
	copy.DouyinUID = ""
	copy.BindingID = 0
	copy.OwnerLifecycleNo = 0
	copy.OwnerAccount = ""
	copy.OwnerState = ""
	return copy
}

func publicAdminRun(run domain.Run) domain.Run {
	copy := cloneRun(run)
	if len(copy.Targets) > 0 {
		copy.MethodCounts = domain.CountMethods(copy.Targets)
	}
	if copy.SnapshotTargetCount > 0 && copy.SelectedTargetCount == 0 && copy.SkippedDailyLimitCount == 0 {
		// Records created before daily target quotas selected the complete snapshot.
		copy.SelectedTargetCount = copy.SnapshotTargetCount
	}
	if copy.DisplayID == "" && len(copy.ID) >= 6 {
		location, err := time.LoadLocation("Asia/Shanghai")
		if err != nil {
			location = time.FixedZone("Asia/Shanghai", 8*60*60)
		}
		copy.DisplayID = "R-" + copy.CreatedAt.In(location).Format("20060102") + "-" + strings.ToUpper(copy.ID[:6])
	}
	copy.OwnerID = ""
	for index := range copy.Targets {
		sanitizePublicTarget(&copy.Targets[index])
	}
	return copy
}

func sanitizePublicTarget(target *domain.Target) {
	if target.LocateMethod == "" {
		if (!target.FastScanSeen && target.LocateAttempts > 0) || target.LocateAttempts > 1 {
			target.LocateMethod = "precise_fallback"
		} else if target.FastScanSeen {
			target.LocateMethod = "fast_scan"
		}
	}
	if target.SentAt == nil && target.Status == domain.TargetSent && !target.UpdatedAt.IsZero() {
		value := target.UpdatedAt
		target.SentAt = &value
	}
	if target.FailedAt == nil && target.Status.Terminal() && target.Status != domain.TargetSent && target.Status != domain.TargetDryRunVerified && !target.UpdatedAt.IsZero() {
		value := target.UpdatedAt
		target.FailedAt = &value
	}
	target.ConversationID = ""
	target.ShortID = ""
}

func runFinished(status domain.RunStatus) bool {
	return status == domain.RunCompleted || status == domain.RunCompletedWithErrors || status == domain.RunAborted
}
