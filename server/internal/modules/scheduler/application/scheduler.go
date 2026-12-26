package application

import (
	"context"
	"errors"
	"log"
	"sort"
	"sparkpilot/server/internal/modules/scheduler/domain"
	"time"
)

const missedScheduleGrace = 10 * time.Minute
const workerHeartbeatInterval = 5 * time.Second
const scheduledRetryDelay = 15 * time.Minute

type Scheduler struct {
	queue        QueueRepository
	executor     Executor
	permitted    bool
	entitlements EntitlementProvider
	targetUsage  TargetUsageProvider
}

func NewScheduler(queue QueueRepository, executor Executor, permitted bool, entitlements EntitlementProvider, targetUsage TargetUsageProvider) *Scheduler {
	return &Scheduler{queue: queue, executor: executor, permitted: permitted, entitlements: entitlements, targetUsage: targetUsage}
}

type TierScheduledLimitRepository interface {
	TierScheduledLimit(ownerID string, at time.Time) (int, error)
}

func (s *Scheduler) scheduledLimit(ownerID string, at time.Time) int {
	if repo, ok := s.queue.(TierScheduledLimitRepository); ok {
		if limit, err := repo.TierScheduledLimit(ownerID, at); err == nil && limit > 0 {
			return limit
		}
	}
	return domain.DailyScheduledRunLimit
}

func (s *Scheduler) DailyUsage(ownerID, douyinUID string) (domain.DailyUsage, error) {
	now := time.Now()
	localDate, scheduledUsed, err := s.queue.DailyOperationUsage(ownerID, douyinUID, now)
	if err != nil {
		return domain.DailyUsage{}, err
	}
	result := domain.DailyUsage{
		LocalDate: localDate,
		Scheduled: domain.LimitedUsage(scheduledUsed, s.scheduledLimit(ownerID, now)),
	}
	if s.targetUsage == nil {
		return domain.DailyUsage{}, errors.New("daily target usage unavailable")
	}
	used, limit, unlimited, err := s.targetUsage.DailyTargetUsage(ownerID, douyinUID, now)
	if err != nil {
		return domain.DailyUsage{}, err
	}
	douyinUsed, err := s.targetUsage.DailyDouyinTargetUsage(ownerID, douyinUID, now)
	if err != nil {
		return domain.DailyUsage{}, err
	}
	result.DouyinTargetsUsed = douyinUsed
	if unlimited {
		result.DailyTargets = domain.DailyUsageMetric{Used: used, Unlimited: true}
	} else {
		result.DailyTargets = domain.LimitedUsage(used, limit)
	}
	return result, nil
}

func (s *Scheduler) Enabled() bool {
	if !s.permitted {
		return false
	}
	enabled, err := s.queue.RealSendingEnabled()
	return err == nil && enabled
}

func (s *Scheduler) SetEnabled(adminID string, enabled bool) error {
	if !s.permitted {
		return ErrSendingDisabled
	}
	return s.queue.SetRealSendingEnabled(adminID, enabled, time.Now())
}

func (s *Scheduler) Start(ctx context.Context) error {
	if !s.permitted {
		return nil
	}
	if err := s.queue.RecoverInterrupted(time.Now()); err != nil {
		return err
	}
	go s.scheduleLoop(ctx)
	go s.workerLoop(ctx)
	return nil
}

func (s *Scheduler) EnqueueTest(ownerID, douyinUID string) (domain.Job, error) {
	if !s.Enabled() {
		return domain.Job{}, ErrSendingDisabled
	}
	if s.entitlements != nil {
		active, err := s.entitlements.HasActive(ownerID, time.Now())
		if err != nil {
			return domain.Job{}, err
		}
		if !active {
			return domain.Job{}, ErrSubscriptionEnded
		}
	}
	return s.queue.EnqueueTest(ownerID, douyinUID, time.Now())
}

func (s *Scheduler) GetJob(ownerID string, id int64) (domain.Job, error) {
	return s.queue.GetJob(ownerID, id)
}

func (s *Scheduler) GetAllJob(adminID string, id int64) (domain.Job, error) {
	return s.queue.GetAllJob(adminID, id)
}

func (s *Scheduler) ListJobs(ownerID string, filter domain.JobFilter) (domain.JobPage, error) {
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return s.queue.ListJobs(ownerID, filter)
}

func (s *Scheduler) ListAllJobs(adminID string, filter domain.JobFilter) (domain.JobPage, error) {
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return s.queue.ListAllJobs(adminID, filter)
}

func (s *Scheduler) PreviewSchedules(ownerID string, now time.Time) ([]domain.SchedulePreview, error) {
	configs, err := s.queue.ListScheduleConfigs(ownerID)
	if err != nil {
		return nil, err
	}
	realSendingEnabled := s.Enabled()
	previews := make([]domain.SchedulePreview, 0, len(configs))
	for _, config := range configs {
		_, scheduledUsed, usageErr := s.queue.DailyOperationUsage(ownerID, config.DouyinUID, now)
		if usageErr != nil {
			return nil, usageErr
		}
		next, calculateErr := domain.NextEligibleOccurrences(
			now,
			config.Timezone,
			config.ScheduleTimes,
			2,
			scheduledUsed,
			s.scheduledLimit(ownerID, now),
		)
		if calculateErr != nil {
			return nil, calculateErr
		}
		previews = append(previews, domain.SchedulePreview{
			DouyinUID: config.DouyinUID, AccountNickname: config.AccountNickname,
			AutomaticSendingEnabled: config.AutomaticSendingEnabled,
			RealSendingEnabled:      realSendingEnabled, Timezone: config.Timezone,
			ScheduleTimes: config.ScheduleTimes, NextOccurrences: next,
		})
	}
	sort.Slice(previews, func(i, j int) bool {
		if len(previews[i].NextOccurrences) == 0 {
			return false
		}
		if len(previews[j].NextOccurrences) == 0 {
			return true
		}
		return previews[i].NextOccurrences[0].Before(previews[j].NextOccurrences[0])
	})
	return previews, nil
}

func (s *Scheduler) scheduleLoop(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		if s.Enabled() {
			if _, err := s.queue.EnqueueDueScheduled(time.Now(), missedScheduleGrace); err != nil {
				log.Printf("automation scheduler: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Scheduler) workerLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if !s.Enabled() {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				continue
			}
		}
		job, err := s.queue.ClaimNext(time.Now())
		if err == nil {
			heartbeatDone := make(chan struct{})
			go s.heartbeatLoop(ctx, job.ID, heartbeatDone)
			runID, executeErr := s.executor.Execute(job, func(runID string) error {
				return s.queue.AttachRun(job.ID, runID)
			})
			close(heartbeatDone)
			failure := ""
			if executeErr != nil {
				failure = executeErr.Error()
			}
			if completeErr := s.queue.Complete(job.ID, runID, failure, time.Now()); completeErr != nil {
				log.Printf("automation queue complete: %v", completeErr)
			} else if job.Source == "scheduled" && runID != "" {
				if retryRepo, ok := s.queue.(RetryQueueRepository); ok {
					now := time.Now()
					if retried, retryErr := retryRepo.EnqueueScheduledRetry(job, runID, now, scheduledRetryDelay); retryErr != nil {
						log.Printf("automation queue schedule retry: %v", retryErr)
					} else if retried {
						log.Printf("automation queue scheduled retry queued for job=%d run=%s after %s", job.ID, runID, scheduledRetryDelay)
					}
				}
			}
		} else if !errors.Is(err, ErrQueueEmpty) {
			log.Printf("automation queue claim: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Scheduler) heartbeatLoop(ctx context.Context, jobID int64, done <-chan struct{}) {
	ticker := time.NewTicker(workerHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case now := <-ticker.C:
			if err := s.queue.Heartbeat(jobID, now); err != nil {
				log.Printf("automation queue heartbeat: %v", err)
			}
		}
	}
}
